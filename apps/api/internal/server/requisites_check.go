package server

// The daily check of the courts' state duty requisites: our payment slip
// prints them, and a change on the court's side must stop the slip before
// someone pays to an old account. A page that cannot be read is not a
// change: the slip stays on until 3 failed checks in a row.

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/store"
)

// requisitesURLs are the courts' own slips (a var for tests).
var requisitesURLs = map[string]string{
	"msk": "https://msk.arbitr.ru/process/duty/invoice?gp=1&sum=1",
	"mo":  "https://asmo.arbitr.ru/process/duty/invoice?gp=1&sum=1",
}

// requisitesSites name the courts' sites in notices and on the slip.
var requisitesSites = map[string]string{"msk": "msk.arbitr.ru", "mo": "asmo.arbitr.ru"}

const (
	requisitesAgent      = "dogovor-ai-requisites-check/1.0"
	requisitesTimeout    = 15 * time.Second
	requisitesMaxPage    = 2 << 20
	requisitesFirstCheck = time.Minute
	requisitesEvery      = 24 * time.Hour
	requisitesWake       = time.Hour
)

var requisitesClient = &http.Client{Timeout: requisitesTimeout}

func toCalcRequisites(r store.Requisites) calc.Requisites {
	return calc.Requisites{Payee: r.Payee, INN: r.INN, KPP: r.KPP, Account: r.Account, Bank: r.Bank, BIK: r.BIK,
		CorrAccount: r.CorrAccount, OKTMO: r.OKTMO, KBK: r.KBK, Purpose: r.Purpose}
}

func fromCalcRequisites(r calc.Requisites) store.Requisites {
	return store.Requisites{Payee: r.Payee, INN: r.INN, KPP: r.KPP, Account: r.Account, Bank: r.Bank, BIK: r.BIK,
		CorrAccount: r.CorrAccount, OKTMO: r.OKTMO, KBK: r.KBK, Purpose: r.Purpose}
}

// nextState is the court's state after one check, and the notice for the
// admins ("" for none). A read that matches ours turns the slip back on; a
// different one turns it off (one notice per change); a failed read counts
// up and turns the slip off on the 3rd in a row, unless it is already off
// for a change.
func nextState(cur store.RequisitesState, read *calc.Requisites, readErr error, now time.Time) (store.RequisitesState, string) {
	next := cur
	next.CheckedAt = &now
	site := requisitesSites[cur.Court]
	if readErr != nil || read == nil {
		// Until someone acts, every check reminds: a notice Telegram did not
		// take goes out with the next one.
		if cur.Status == store.RequisitesMismatch {
			return next, "Напоминание: реквизиты госпошлины на " + site + " всё ещё отличаются — квитанция отключена, проверьте в админке"
		}
		next.FailCount = 1
		if cur.Status == store.RequisitesCheckFailed {
			next.FailCount = cur.FailCount + 1
		}
		next.Status = store.RequisitesCheckFailed
		switch {
		case next.FailCount == store.RequisitesMaxFails:
			return next, "Проверка реквизитов госпошлины на " + site + " не работает — квитанция отключена"
		case next.FailCount > store.RequisitesMaxFails:
			return next, "Напоминание: проверка реквизитов госпошлины на " + site + " по-прежнему не работает — квитанция отключена"
		}
		return next, ""
	}
	// The court swapped its KBKs, but ours is still on the page: the slip
	// keeps ours, and nothing changed.
	if slices.Contains(read.KBKs, cur.Ours.KBK) {
		r := *read
		r.KBK = cur.Ours.KBK
		read = &r
	}
	seen := fromCalcRequisites(*read)
	next.Seen, next.SeenAt, next.FailCount = &seen, &now, 0
	if calc.SameRequisites(toCalcRequisites(cur.Ours), *read) {
		next.Status, next.MatchedAt = store.RequisitesOK, &now
		return next, ""
	}
	next.Status = store.RequisitesMismatch
	if cur.Status == store.RequisitesMismatch && cur.Seen != nil && calc.SameRequisites(toCalcRequisites(*cur.Seen), *read) {
		return next, "Напоминание: реквизиты госпошлины на " + site + " всё ещё отличаются — квитанция отключена, проверьте в админке"
	}
	return next, "Реквизиты госпошлины на " + site + " изменились — квитанция отключена, проверьте в админке"
}

// readCourtSlip fetches and parses a court's slip page.
func readCourtSlip(ctx context.Context, url string) (calc.Requisites, error) {
	page, err := fetchCourt(ctx, url, requisitesMaxPage)
	if err != nil {
		return calc.Requisites{}, err
	}
	return calc.ParseInvoice(page)
}

// checkRequisitesOnce checks each court not checked in the last day (the
// time is in the database, so a restart or a second server does not ask
// the court again). Two servers may still check at the same moment: they
// save the same state, and the shared notice claim lets one of them post.
func (s *Server) checkRequisitesOnce(ctx context.Context) {
	for court, url := range requisitesURLs {
		cur, err := s.Store.GetRequisites(ctx, court)
		if err != nil {
			s.Log.Error("requisites check", "court", court, "err", err)
			continue
		}
		if cur.CheckedAt != nil && time.Since(*cur.CheckedAt) < requisitesEvery {
			continue
		}
		read, readErr := readCourtSlip(ctx, url)
		if readErr != nil {
			if ctx.Err() != nil {
				return
			}
			s.Log.Warn("requisites check: court slip not read", "court", court, "err", readErr)
		}
		readPtr := &read
		if readErr != nil {
			readPtr = nil
		}
		next, notice := nextState(cur, readPtr, readErr, time.Now())
		if err := s.Store.SaveRequisitesCheck(ctx, next); err != nil {
			if errors.Is(err, store.ErrRequisitesChanged) {
				s.Log.Info("requisites check: confirmed meanwhile, outcome dropped", "court", court)
			} else {
				s.Log.Error("requisites check: save", "court", court, "err", err)
			}
			continue
		}
		if next.Status != cur.Status {
			s.Log.Info("requisites check", "court", court, "status", next.Status, "fails", next.FailCount)
		}
		if notice == "" || !s.claimNotice("requisites:"+court+":"+notice, 1, requisitesEvery-time.Hour) {
			continue
		}
		if s.NotifyAdmins == nil {
			s.Log.Error("requisites check: no Telegram for the notice", "court", court, "status", next.Status)
			continue
		}
		s.NotifyAdmins(notice, func() { s.Log.Error("requisites check: notice not sent", "court", court) })
	}
}

// RunRequisitesCheck looks a minute after start and then every hour for
// courts due a check of their requisites, and for the duty rates due a
// check against the court's calculator (once a day each), until ctx ends.
func (s *Server) RunRequisitesCheck(ctx context.Context) {
	wait := requisitesFirstCheck
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		s.checkRequisitesOnce(ctx)
		s.checkDutyRatesOnce(ctx)
		wait = requisitesWake
	}
}
