package server

// The state duty rates: the site counts by the rates in the database, and
// a daily check reads the arbitration court's own calculator. Rates read
// there are untrusted (a minified script of another site): a difference is
// shown to the admins, who apply it; it never applies itself. A page that
// cannot be read is not a change.

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"time"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

// dutyCalcURL is the court's calculator page (a var for tests).
var dutyCalcURL = "https://msk.arbitr.ru/process/duty/calc"

// courtCalcURL is where users are sent to compare while the rates differ.
const courtCalcURL = "https://msk.arbitr.ru/process/duty/calc"

const (
	dutyScriptMax   = 4 << 20
	ratesSite       = "msk.arbitr.ru"
	ratesChangedMsg = "Ставки госпошлины в калькуляторе " + ratesSite + " изменились — проверьте и примените их в админке («Реквизиты пошлины»)"
	ratesBrokenMsg  = "Проверка ставок госпошлины на " + ratesSite + " не работает — сайт считает по прежним ставкам"
	// Reminders while nobody has acted on a change or a broken check.
	ratesRemindChangedMsg = "Напоминание: ставки госпошлины в калькуляторе " + ratesSite + " всё ещё отличаются от наших — проверьте и примените их в админке («Реквизиты пошлины»)"
	ratesRemindBrokenMsg  = "Напоминание: проверка ставок госпошлины на " + ratesSite + " по-прежнему не работает — сайт считает по прежним ставкам"
)

// ratesSeeded is when the seed rates were compared with the court's
// calculator (shown as the check date until the first daily check).
var ratesSeeded = time.Date(2026, 12, 6, 0, 0, 0, 0, time.FixedZone("MSK", 3*3600))

func oursOnCourt(r calc.DutyRates) calc.CourtRates {
	return calc.CourtRates{Arbitration: r.Arbitration, Fixed: r.Fixed}
}

// nextRatesState is the state after one check and the notice for the
// admins ("" for none): the same read as ours is ok; a different one is a
// change (one notice per change); a failed read counts up and is reported
// on the 3rd in a row, unless a change is already waiting.
func nextRatesState(cur store.DutyRatesState, read *calc.CourtRates, readErr error, now time.Time) (store.DutyRatesState, string) {
	next := cur
	next.CheckedAt = &now
	if readErr != nil || read == nil {
		// Until someone acts, every check reminds: a notice Telegram did not
		// take goes out with the next one.
		if cur.Status == store.RequisitesMismatch {
			return next, ratesRemindChangedMsg
		}
		next.FailCount = 1
		if cur.Status == store.RequisitesCheckFailed {
			next.FailCount = cur.FailCount + 1
		}
		next.Status = store.RequisitesCheckFailed
		switch {
		case next.FailCount == store.RequisitesMaxFails:
			return next, ratesBrokenMsg
		case next.FailCount > store.RequisitesMaxFails:
			return next, ratesRemindBrokenMsg
		}
		return next, ""
	}
	seen := *read
	next.Seen, next.SeenAt, next.FailCount = &seen, &now, 0
	if reflect.DeepEqual(oursOnCourt(cur.Ours), seen) {
		next.Status, next.MatchedAt = store.RequisitesOK, &now
		return next, ""
	}
	next.Status = store.RequisitesMismatch
	if cur.Status == store.RequisitesMismatch && cur.Seen != nil && reflect.DeepEqual(*cur.Seen, seen) {
		return next, ratesRemindChangedMsg
	}
	return next, ratesChangedMsg
}

// onCourtSite lets a court page redirect only within its own host over
// HTTPS: never to another host (an internal address) or to plain http.
func onCourtSite(req *http.Request, via []*http.Request) error {
	if len(via) >= 5 {
		return errors.New("too many redirects")
	}
	if req.URL.Scheme != "https" || req.URL.Host != via[0].URL.Host {
		return errors.New("the court's page redirects off its site")
	}
	return nil
}

// fetchCourt reads a court page (at most limit bytes) as the checks do.
func fetchCourt(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", requisitesAgent)
	client := *requisitesClient
	client.CheckRedirect = onCourtSite
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("court answered %d", res.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > limit {
		return nil, errors.New("court page too large")
	}
	return body, nil
}

// readCourtRates opens the calculator page, finds its script and reads the
// rates from it.
func readCourtRates(ctx context.Context) (calc.CourtRates, error) {
	page, err := fetchCourt(ctx, dutyCalcURL, requisitesMaxPage)
	if err != nil {
		return calc.CourtRates{}, err
	}
	script, err := calc.CourtScriptURL(page, dutyCalcURL)
	if err != nil {
		return calc.CourtRates{}, err
	}
	js, err := fetchCourt(ctx, script, dutyScriptMax)
	if err != nil {
		return calc.CourtRates{}, err
	}
	return calc.ParseCourtCalc(js)
}

// checkDutyRatesOnce checks the rates if the last check is a day old (the
// time is in the database, so a restart does not ask the court again).
func (s *Server) checkDutyRatesOnce(ctx context.Context) {
	cur, err := s.Store.GetDutyRates(ctx)
	if err != nil {
		s.Log.Error("duty rates check", "err", err)
		return
	}
	if cur.CheckedAt != nil && time.Since(*cur.CheckedAt) < requisitesEvery {
		return
	}
	read, readErr := readCourtRates(ctx)
	var readPtr *calc.CourtRates
	if readErr != nil {
		if ctx.Err() != nil {
			return
		}
		s.Log.Warn("duty rates check: court calculator not read", "err", readErr)
	} else {
		readPtr = &read
	}
	next, notice := nextRatesState(cur, readPtr, readErr, time.Now())
	if err := s.Store.SaveDutyRatesCheck(ctx, next); err != nil {
		if errors.Is(err, store.ErrRatesChanged) {
			s.Log.Info("duty rates check: applied meanwhile, outcome dropped")
		} else {
			s.Log.Error("duty rates check: save", "err", err)
		}
		return
	}
	if next.Status != cur.Status {
		s.Log.Info("duty rates check", "status", next.Status, "fails", next.FailCount)
	}
	// One notice per distinct read: a second change within a day is told
	// too (the key is what the court showed, not the notice's text).
	key := "duty_rates:" + notice
	if next.Seen != nil && next.Status == store.RequisitesMismatch {
		raw, _ := json.Marshal(next.Seen)
		key += fmt.Sprintf(":%x", sha256.Sum256(raw))
	}
	if notice == "" || !s.claimNotice(key, 1, requisitesEvery-time.Hour) {
		return
	}
	if s.NotifyAdmins == nil {
		s.Log.Error("duty rates check: no Telegram for the notice", "status", next.Status)
		return
	}
	s.NotifyAdmins(notice, func() { s.Log.Error("duty rates check: notice not sent") })
}

// Allow one missed daily run. An unresolved mismatch takes precedence.
func dutyCheck(status string, matched *time.Time, now time.Time) string {
	switch status {
	case store.RequisitesMismatch, store.RequisitesCheckFailed:
		return status
	case store.RequisitesOK:
		if matched != nil && !matched.After(now) && now.Sub(*matched) < 48*time.Hour {
			return "ok"
		}
	}
	return "stale"
}

// dutyRates gives the calculator page the rates it counts by; changed: the
// court's calculator shows other rates and an admin has not looked yet.
func (s *Server) dutyRates(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetDutyRates(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	checked := ratesSeeded
	if st.MatchedAt != nil {
		checked = *st.MatchedAt
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	httpx.JSON(w, http.StatusOK, map[string]any{"rates": st.Ours, "verification": dutyCheck(st.Status, st.MatchedAt, time.Now()), "matchedAt": st.MatchedAt, "changed": st.Changed(), "checkedAt": checked, "courtCalcUrl": courtCalcURL})
}

func (s *Server) adminDutyRates(w http.ResponseWriter, r *http.Request) {
	st, err := s.Store.GetDutyRates(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": st, "site": ratesSite, "courtCalcUrl": courtCalcURL})
}

// adminDutyRatesConfirm applies what the check read on the court's
// calculator, exactly the check the admin saw. Audited.
func (s *Server) adminDutyRatesConfirm(w http.ResponseWriter, r *http.Request) {
	shown, ok := shownRead(w, r)
	if !ok {
		return
	}
	actor := sessionFrom(r).User.ID
	before, err := s.Store.GetDutyRates(r.Context())
	if err != nil {
		s.fail(w, err)
		return
	}
	st, err := s.Store.ConfirmDutyRates(r.Context(), actor, shown)
	switch {
	case errors.Is(err, store.ErrNothingSeen):
		httpx.Error(w, http.StatusConflict, "nothing_seen", "Проверка ещё ничего не прочитала на сайте суда")
		return
	case errors.Is(err, store.ErrRatesStale):
		httpx.Error(w, http.StatusConflict, "rates_stale", "Ставки на сайте суда обновились — посмотрите ещё раз")
		return
	case err != nil:
		s.fail(w, err)
		return
	}
	if err := s.Store.AddAudit(r.Context(), actor, "duty_rates.confirm", "arbitration", map[string]any{"before": oursOnCourt(before.Ours), "after": oursOnCourt(st.Ours)}); err != nil {
		s.Log.Error("audit failed", "action", "duty_rates.confirm", "err", err)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"state": st})
}
