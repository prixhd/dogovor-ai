package server

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/store"
)

const (
	noticeChanged = "Реквизиты госпошлины на msk.arbitr.ru изменились — квитанция отключена, проверьте в админке"
	noticeBroken  = "Проверка реквизитов госпошлины на msk.arbitr.ru не работает — квитанция отключена"
	remindChanged = "Напоминание: реквизиты госпошлины на msk.arbitr.ru всё ещё отличаются — квитанция отключена, проверьте в админке"
	remindBroken  = "Напоминание: проверка реквизитов госпошлины на msk.arbitr.ru по-прежнему не работает — квитанция отключена"
)

func TestNextState(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	ours := store.Requisites{Payee: "Казначейство России (ФНС России)", INN: "7727406020", KPP: "770701001", Account: "03100643000000018500",
		Bank: "ОКЦ № 7 ГУ Банка России по ЦФО//УФК по Тульской области, г. Тула", BIK: "017003983", CorrAccount: "40102810445370000059",
		OKTMO: "45914000", KBK: "18210801000011050110", Purpose: "Государственная пошлина за рассмотрение иска в Арбитражном суде города Москвы"}
	same := toCalcRequisites(ours)
	same.Bank = "ОКЦ №7 ГУ БАНКА РОССИИ ПО ЦФО//УФК по Тульской области, г. Тула"
	other := same
	other.OKTMO = "45000000"
	otherSeen := fromCalcRequisites(other)
	st := func(status string, fails int, seen *store.Requisites) store.RequisitesState {
		return store.RequisitesState{Court: "msk", Ours: ours, Status: status, FailCount: fails, Seen: seen}
	}
	broken := errors.New("timeout")
	for _, tc := range []struct {
		name       string
		cur        store.RequisitesState
		read       *calc.Requisites
		err        error
		wantStatus string
		wantFails  int
		wantNotice string
	}{
		{"same", st(store.RequisitesOK, 0, nil), &same, nil, store.RequisitesOK, 0, ""},
		{"changed", st(store.RequisitesOK, 0, nil), &other, nil, store.RequisitesMismatch, 0, noticeChanged},
		{"first failure", st(store.RequisitesOK, 0, nil), nil, broken, store.RequisitesCheckFailed, 1, ""},
		{"second failure", st(store.RequisitesCheckFailed, 1, nil), nil, broken, store.RequisitesCheckFailed, 2, ""},
		{"third failure", st(store.RequisitesCheckFailed, 2, nil), nil, broken, store.RequisitesCheckFailed, 3, noticeBroken},
		{"fourth failure", st(store.RequisitesCheckFailed, 3, nil), nil, broken, store.RequisitesCheckFailed, 4, remindBroken},
		{"back after failures", st(store.RequisitesCheckFailed, 3, nil), &same, nil, store.RequisitesOK, 0, ""},
		{"the same change again", st(store.RequisitesMismatch, 0, &otherSeen), &other, nil, store.RequisitesMismatch, 0, remindChanged},
		{"failure while changed", st(store.RequisitesMismatch, 0, &otherSeen), nil, broken, store.RequisitesMismatch, 0, remindChanged},
		{"court reverted", st(store.RequisitesMismatch, 0, &otherSeen), &same, nil, store.RequisitesOK, 0, ""},
	} {
		got, notice := nextState(tc.cur, tc.read, tc.err, now)
		if got.Status != tc.wantStatus || got.FailCount != tc.wantFails || notice != tc.wantNotice || got.CheckedAt == nil || !got.CheckedAt.Equal(now) {
			t.Errorf("%s: got %s,%d %q", tc.name, got.Status, got.FailCount, notice)
		}
		if tc.read != nil && (got.Seen == nil || got.Seen.OKTMO != tc.read.OKTMO || got.SeenAt == nil || !got.SeenAt.Equal(now)) {
			t.Errorf("%s: seen %+v at %v", tc.name, got.Seen, got.SeenAt)
		}
		if tc.read == nil && got.SeenAt != tc.cur.SeenAt {
			t.Errorf("%s: a failed check moved seen_at to %v", tc.name, got.SeenAt)
		}
		if got.Ours != ours {
			t.Errorf("%s: ours changed", tc.name)
		}
		// Only a read that matches ours dates «Реквизиты сверены».
		matched := tc.wantStatus == store.RequisitesOK && tc.err == nil
		if matched != (got.MatchedAt != nil && got.MatchedAt.Equal(now)) {
			t.Errorf("%s: matched at %v", tc.name, got.MatchedAt)
		}
	}
}

// restoreMsk puts the msk row back as seeded (store tests use "mo").
func restoreMsk(t *testing.T, s *Server) {
	t.Helper()
	before, err := s.Store.GetRequisites(context.Background(), "msk")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.DB.Exec(context.Background(), `UPDATE duty_requisites SET ours = $1, seen = NULL, status = 'ok', fail_count = 0, checked_at = NULL, seen_at = NULL, matched_at = NULL, confirmed_by = NULL, confirmed_at = NULL WHERE court = 'msk'`, before.Ours)
	})
}

func TestRunRequisitesCheckOnce(t *testing.T) {
	page, err := os.ReadFile("../calc/testdata/msk-invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	page = bytes.Replace(page, []byte(`okato="45914000"`), []byte(`okato="45000000"`), 1)
	var agent string
	court := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		agent = r.UserAgent()
		_, _ = w.Write(page)
	}))
	defer court.Close()
	saved := requisitesURLs
	requisitesURLs = map[string]string{"msk": court.URL}
	t.Cleanup(func() { requisitesURLs = saved })

	var mu sync.Mutex
	var notices []string
	_, s := newTestServer(t, func(s *Server) {
		s.NotifyAdmins = func(text string, _ func()) { mu.Lock(); notices = append(notices, text); mu.Unlock() }
	})
	restoreMsk(t, s)
	s.checkRequisitesOnce(context.Background())
	s.checkRequisitesOnce(context.Background())
	st, err := s.Store.GetRequisites(context.Background(), "msk")
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != store.RequisitesMismatch || st.Seen == nil || st.Seen.OKTMO != "45000000" || st.Ours.OKTMO != "45914000" {
		t.Fatalf("state %+v", st)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(notices) != 1 || notices[0] != noticeChanged {
		t.Fatalf("notices %q", notices)
	}
	if agent != "dogovor-ai-requisites-check/1.0" {
		t.Fatalf("user agent %q", agent)
	}
}

// A court page that is not a slip counts as a failed check: the slip
// stays on, nothing is read into "seen".
func TestRequisitesCheckOfAStubPage(t *testing.T) {
	court := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("<html>Технические работы</html>"))
	}))
	defer court.Close()
	saved := requisitesURLs
	requisitesURLs = map[string]string{"msk": court.URL}
	t.Cleanup(func() { requisitesURLs = saved })
	_, s := newTestServer(t)
	restoreMsk(t, s)
	s.checkRequisitesOnce(context.Background())
	st, _ := s.Store.GetRequisites(context.Background(), "msk")
	if st.Status != store.RequisitesCheckFailed || st.FailCount != 1 || st.Seen != nil || !st.Available() {
		t.Fatalf("state %+v", st)
	}
}

// A restart (or a second server) does not ask the court again within a
// day: the last check time is in the database.
func TestRequisitesCheckOncePerDay(t *testing.T) {
	page, err := os.ReadFile("../calc/testdata/msk-invoice.html")
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	hits := 0
	court := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		mu.Unlock()
		_, _ = w.Write(page)
	}))
	defer court.Close()
	saved := requisitesURLs
	requisitesURLs = map[string]string{"msk": court.URL}
	t.Cleanup(func() { requisitesURLs = saved })
	_, s := newTestServer(t)
	restoreMsk(t, s)
	s.checkRequisitesOnce(context.Background())
	s.checkRequisitesOnce(context.Background())
	mu.Lock()
	defer mu.Unlock()
	if hits != 1 {
		t.Fatalf("court asked %d times", hits)
	}
	st, _ := s.Store.GetRequisites(context.Background(), "msk")
	if st.Status != store.RequisitesOK || st.CheckedAt == nil {
		t.Fatalf("state %+v", st)
	}
}

// The court swapped its two KBKs: ours is still on the page, so nothing
// changed and the slip keeps our KBK.
func TestNextStateKBKSwap(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	ours := store.Requisites{Payee: "Казначейство России (ФНС России)", INN: "7727406020", KPP: "770701001", Account: "03100643000000018500",
		Bank: "ОКЦ № 7", BIK: "017003983", CorrAccount: "40102810445370000059", OKTMO: "45914000", KBK: "18210801000011050110", Purpose: "Госпошлина"}
	read := toCalcRequisites(ours)
	read.KBK = "18210801000011060110"
	read.KBKs = []string{"18210801000011060110", "18210801000011050110"}
	next, notice := nextState(store.RequisitesState{Court: "msk", Ours: ours, Status: store.RequisitesOK}, &read, nil, now)
	if next.Status != store.RequisitesOK || notice != "" || next.Seen == nil || next.Seen.KBK != ours.KBK {
		t.Fatalf("%+v %q", next, notice)
	}
	read.KBKs = []string{"18210801000011060110"}
	if next, _ := nextState(store.RequisitesState{Court: "msk", Ours: ours, Status: store.RequisitesOK}, &read, nil, now); next.Status != store.RequisitesMismatch {
		t.Fatalf("our KBK gone: %+v", next)
	}
}
