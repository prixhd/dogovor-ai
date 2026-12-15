package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/testutil"
)

const (
	ratesNoticeChangedText = "Ставки госпошлины в калькуляторе msk.arbitr.ru изменились — проверьте и примените их в админке («Реквизиты пошлины»)"
	ratesNoticeBrokenText  = "Проверка ставок госпошлины на msk.arbitr.ru не работает — сайт считает по прежним ставкам"
	ratesRemindChanged     = "Напоминание: ставки госпошлины в калькуляторе msk.arbitr.ru всё ещё отличаются от наших — проверьте и примените их в админке («Реквизиты пошлины»)"
	ratesRemindBroken      = "Напоминание: проверка ставок госпошлины на msk.arbitr.ru по-прежнему не работает — сайт считает по прежним ставкам"
)

// restoreDutyRates takes the shared rates row's lock (the store tests use
// it at the same time) and puts the seed back after the test.
func restoreDutyRates(t *testing.T, s *Server) {
	t.Helper()
	testutil.LockDutyRates(t, s.DB)
	reset := func() {
		_, _ = s.DB.Exec(context.Background(), `UPDATE duty_rates SET ours = $1, seen = NULL, status = 'ok', fail_count = 0, checked_at = NULL, seen_at = NULL, matched_at = NULL, confirmed_by = NULL, confirmed_at = NULL`, calc.DefaultDutyRates())
	}
	reset()
	t.Cleanup(reset)
}

func seedCourtRates() calc.CourtRates {
	d := calc.DefaultDutyRates()
	return calc.CourtRates{Arbitration: d.Arbitration, Fixed: d.Fixed}
}

// raisedCourtRates: the court raised the cassation fee for organisations.
func raisedCourtRates() calc.CourtRates {
	c := seedCourtRates()
	c.Fixed = map[string]map[string]float64{}
	for k, v := range seedCourtRates().Fixed {
		c.Fixed[k] = map[string]float64{"person": v["person"], "org": v["org"]}
	}
	c.Fixed["cassation"]["org"] = 60_000
	return c
}

func TestNextRatesState(t *testing.T) {
	now := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	same, other := seedCourtRates(), raisedCourtRates()
	st := func(status string, fails int, seen *calc.CourtRates) store.DutyRatesState {
		return store.DutyRatesState{Ours: calc.DefaultDutyRates(), Status: status, FailCount: fails, Seen: seen}
	}
	broken := errors.New("timeout")
	for _, tc := range []struct {
		name       string
		cur        store.DutyRatesState
		read       *calc.CourtRates
		err        error
		wantStatus string
		wantFails  int
		wantNotice string
	}{
		{"same", st(store.RequisitesOK, 0, nil), &same, nil, store.RequisitesOK, 0, ""},
		{"changed", st(store.RequisitesOK, 0, nil), &other, nil, store.RequisitesMismatch, 0, ratesNoticeChangedText},
		{"first failure", st(store.RequisitesOK, 0, nil), nil, broken, store.RequisitesCheckFailed, 1, ""},
		{"third failure", st(store.RequisitesCheckFailed, 2, nil), nil, broken, store.RequisitesCheckFailed, 3, ratesNoticeBrokenText},
		// Until someone acts, every check reminds (a notice Telegram did not
		// take goes out with the next one).
		{"fourth failure", st(store.RequisitesCheckFailed, 3, nil), nil, broken, store.RequisitesCheckFailed, 4, ratesRemindBroken},
		{"back after failures", st(store.RequisitesCheckFailed, 3, nil), &same, nil, store.RequisitesOK, 0, ""},
		{"the same change again", st(store.RequisitesMismatch, 0, &other), &other, nil, store.RequisitesMismatch, 0, ratesRemindChanged},
		{"failure while changed", st(store.RequisitesMismatch, 0, &other), nil, broken, store.RequisitesMismatch, 0, ratesRemindChanged},
		{"court reverted", st(store.RequisitesMismatch, 0, &other), &same, nil, store.RequisitesOK, 0, ""},
	} {
		got, notice := nextRatesState(tc.cur, tc.read, tc.err, now)
		if got.Status != tc.wantStatus || got.FailCount != tc.wantFails || notice != tc.wantNotice || got.CheckedAt == nil || !got.CheckedAt.Equal(now) {
			t.Errorf("%s: got %s,%d %q", tc.name, got.Status, got.FailCount, notice)
		}
		if tc.read != nil && (got.Seen == nil || !reflect.DeepEqual(*got.Seen, *tc.read) || got.SeenAt == nil || !got.SeenAt.Equal(now)) {
			t.Errorf("%s: seen %+v at %v", tc.name, got.Seen, got.SeenAt)
		}
		if tc.read == nil && got.SeenAt != tc.cur.SeenAt {
			t.Errorf("%s: a failed check moved seen_at to %v", tc.name, got.SeenAt)
		}
		if !reflect.DeepEqual(got.Ours, calc.DefaultDutyRates()) {
			t.Errorf("%s: ours changed", tc.name)
		}
		if matched := tc.wantStatus == store.RequisitesOK && tc.err == nil; matched != (got.MatchedAt != nil && got.MatchedAt.Equal(now)) {
			t.Errorf("%s: matched at %v", tc.name, got.MatchedAt)
		}
	}
}

// fakeCourtCalc serves the court's calculator page and its script over
// TLS, as msk.arbitr.ru does.
func fakeCourtCalc(t *testing.T, script string) (*int, *string) {
	t.Helper()
	var mu sync.Mutex
	hits, agent := 0, ""
	court := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits++
		agent = r.UserAgent()
		mu.Unlock()
		switch r.URL.Path {
		case "/process/duty/calc":
			_, _ = w.Write([]byte(`<html><script src="/js/app.js?v=7"></script><calc-duty></calc-duty></html>`))
		case "/js/app.js":
			_, _ = w.Write([]byte(script))
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(court.Close)
	savedURL, savedClient := dutyCalcURL, requisitesClient
	dutyCalcURL, requisitesClient = court.URL+"/process/duty/calc", court.Client()
	t.Cleanup(func() { dutyCalcURL, requisitesClient = savedURL, savedClient })
	return &hits, &agent
}

func courtScriptFixture(t *testing.T) string {
	raw, err := os.ReadFile("../calc/testdata/court-calc.js")
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestDutyRatesCheckFindsAChange(t *testing.T) {
	script := strings.Replace(courtScriptFixture(t), `"Кассационная жалоба",sum:2e4,sum_u:5e4`, `"Кассационная жалоба",sum:2e4,sum_u:6e4`, 1)
	hits, agent := fakeCourtCalc(t, script)
	var mu sync.Mutex
	var notices []string
	_, s := newTestServer(t, func(s *Server) {
		s.NotifyAdmins = func(text string, _ func()) { mu.Lock(); notices = append(notices, text); mu.Unlock() }
	})
	restoreDutyRates(t, s)
	s.checkDutyRatesOnce(context.Background())
	s.checkDutyRatesOnce(context.Background()) // within a day: the court is not asked again
	st, err := s.Store.GetDutyRates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Status != store.RequisitesMismatch || st.Seen == nil || st.Seen.Fixed["cassation"]["org"] != 60_000 || st.Ours.Fixed["cassation"]["org"] != 50_000 {
		t.Fatalf("state %+v", st)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(notices) != 1 || notices[0] != ratesNoticeChangedText {
		t.Fatalf("notices %q", notices)
	}
	if *hits != 2 || *agent != "dogovor-ai-requisites-check/1.0" {
		t.Fatalf("court asked %d times as %q", *hits, *agent)
	}
}

// A page that cannot be read is a failed check, never new rates.
func TestDutyRatesCheckOfAStubPage(t *testing.T) {
	fakeCourtCalc(t, "/* Технические работы */")
	_, s := newTestServer(t)
	restoreDutyRates(t, s)
	s.checkDutyRatesOnce(context.Background())
	st, _ := s.Store.GetDutyRates(context.Background())
	if st.Status != store.RequisitesCheckFailed || st.FailCount != 1 || st.Seen != nil || st.Changed() {
		t.Fatalf("state %+v", st)
	}
}

func TestDutyRatesCheckSameRates(t *testing.T) {
	fakeCourtCalc(t, courtScriptFixture(t))
	_, s := newTestServer(t)
	restoreDutyRates(t, s)
	s.checkDutyRatesOnce(context.Background())
	st, _ := s.Store.GetDutyRates(context.Background())
	if st.Status != store.RequisitesOK || st.MatchedAt == nil || st.Seen == nil {
		t.Fatalf("state %+v", st)
	}
}

type ratesAnswer struct {
	Rates        calc.DutyRates `json:"rates"`
	Changed      bool           `json:"changed"`
	CheckedAt    *time.Time     `json:"checkedAt"`
	CourtCalcURL string         `json:"courtCalcUrl"`
}

// markRatesChanged puts the row into "mismatch" with the raised rates read
// from the court.
func markRatesChanged(t *testing.T, s *Server) time.Time {
	t.Helper()
	st, err := s.Store.GetDutyRates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	seen := raisedCourtRates()
	now := time.Now().Truncate(time.Microsecond)
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, store.RequisitesMismatch, &now, &now
	if err := s.Store.SaveDutyRatesCheck(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	return now
}

func TestPublicDutyRates(t *testing.T) {
	ts, s := newTestServer(t)
	restoreDutyRates(t, s)
	c := newClient(t, ts)
	var a ratesAnswer
	r := c.do("GET", "/duty/rates", nil)
	r.JSON(t, &a)
	// A minute: a warning, new rates show up within about two minutes.
	if cc := r.Header.Get("Cache-Control"); cc != "public, max-age=60" {
		t.Fatalf("cache: %q", cc)
	}
	if r.Code != 200 || a.Changed || a.CheckedAt == nil || a.CourtCalcURL != "https://msk.arbitr.ru/process/duty/calc" || !reflect.DeepEqual(a.Rates, calc.DefaultDutyRates()) {
		t.Fatalf("%d %+v", r.Code, a)
	}
	markRatesChanged(t, s)
	c.do("GET", "/duty/rates", nil).JSON(t, &a)
	if !a.Changed || a.Rates.Fixed["cassation"]["org"] != 50_000 {
		t.Fatalf("a change seen at the court: the site still counts by ours and says so: %+v", a)
	}
}

func TestAdminConfirmDutyRates(t *testing.T) {
	p := &replyAs{reply: "Пошлина за кассационную жалобу — 60 000 ₽."}
	ts, s := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	restoreDutyRates(t, s)
	// Other staff get the admin area's «not found».
	editor := newClient(t, ts)
	asRole(t, s, editor, store.RoleLawyer)
	if r := editor.do("POST", "/admin/duty-rates/confirm", nil); r.Code != 404 {
		t.Fatalf("lawyer: %d", r.Code)
	}
	if r := editor.do("GET", "/admin/duty-rates", nil); r.Code != 404 {
		t.Fatalf("lawyer reads: %d", r.Code)
	}
	admin := newClient(t, ts)
	_, adminID := asRole(t, s, admin, store.RoleAdmin)
	if r := admin.do("POST", "/admin/duty-rates/confirm", map[string]any{"seenAt": time.Now()}); r.Code != 409 || !strings.Contains(r.Body, "nothing_seen") {
		t.Fatalf("nothing read: %d %s", r.Code, r.Body)
	}
	markRatesChanged(t, s)
	var got struct {
		State store.DutyRatesState `json:"state"`
	}
	admin.do("GET", "/admin/duty-rates", nil).JSON(t, &got)
	if got.State.Seen == nil || got.State.Status != store.RequisitesMismatch || got.State.CheckedAt == nil {
		t.Fatalf("admin view %+v", got)
	}
	// The chat warns while the court shows other rates.
	chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей в арбитраж?", nil)
	if !strings.Contains(p.system, "ставки на сайте арбитражного суда изменились") {
		t.Fatalf("no warning in the chat:\n%s", p.system)
	}
	if r := admin.do("POST", "/admin/duty-rates/confirm", nil); r.Code != 400 || !strings.Contains(r.Body, "Не указано, какую проверку вы подтверждаете") {
		t.Fatalf("no seenAt: %d %s", r.Code, r.Body)
	}
	if r := admin.do("POST", "/admin/duty-rates/confirm", map[string]any{"seenAt": got.State.SeenAt}); r.Code != 200 {
		t.Fatalf("confirm: %d %s", r.Code, r.Body)
	}
	st, _ := s.Store.GetDutyRates(context.Background())
	if st.Status != store.RequisitesOK || st.Ours.Fixed["cassation"]["org"] != 60_000 || st.Changed() {
		t.Fatalf("state %+v", st)
	}
	// The journal keeps the court's part of the rates before and after.
	var n int
	var was, now string
	_ = s.DB.QueryRow(context.Background(), `SELECT count(*), max(details->'before'->'fixed'->'cassation'->>'org'), max(details->'after'->'fixed'->'cassation'->>'org') FROM admin_audit WHERE action = 'duty_rates.confirm' AND actor_id::text = $1`, adminID).Scan(&n, &was, &now)
	if n != 1 || was != "50000" || now != "60000" {
		t.Fatalf("audit rows: %d, cassation %q → %q", n, was, now)
	}
	// The chat counts by the applied rates and no longer warns.
	chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей в арбитраж?", nil)
	if strings.Contains(p.system, "ставки на сайте арбитражного суда изменились") || !strings.Contains(p.system, "30 000 ₽") {
		t.Fatalf("after confirm:\n%s", p.system)
	}
}

// A court page may redirect only within its own site over HTTPS: anything
// else (another host, plain http) is a failed read.
func TestCourtFetchKeepsRedirectsOnTheCourtsSite(t *testing.T) {
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("internal"))
	}))
	defer other.Close()
	court := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/away":
			http.Redirect(w, r, other.URL+"/secret", http.StatusFound)
		case "/moved":
			http.Redirect(w, r, "/here", http.StatusMovedPermanently)
		case "/here":
			_, _ = w.Write([]byte("ok"))
		}
	}))
	defer court.Close()
	saved := requisitesClient
	requisitesClient = court.Client()
	t.Cleanup(func() { requisitesClient = saved })
	if _, err := fetchCourt(context.Background(), court.URL+"/away", 1<<10); err == nil {
		t.Fatal("followed a redirect to another host")
	}
	if body, err := fetchCourt(context.Background(), court.URL+"/moved", 1<<10); err != nil || string(body) != "ok" {
		t.Fatalf("a redirect within the site: %q %v", body, err)
	}
}

// Every distinct change is reported, even a second one within a day.
func TestDutyRatesCheckReportsEachChange(t *testing.T) {
	base := courtScriptFixture(t)
	script := strings.Replace(base, `"Кассационная жалоба",sum:2e4,sum_u:5e4`, `"Кассационная жалоба",sum:2e4,sum_u:6e4`, 1)
	fakeCourtCalc(t, script)
	var mu sync.Mutex
	var notices []string
	_, s := newTestServer(t, func(s *Server) {
		s.NotifyAdmins = func(text string, _ func()) { mu.Lock(); notices = append(notices, text); mu.Unlock() }
	})
	restoreDutyRates(t, s)
	s.checkDutyRatesOnce(context.Background())
	_, _ = s.DB.Exec(context.Background(), `UPDATE duty_rates SET checked_at = now() - interval '25 hours'`)
	fakeCourtCalc(t, strings.Replace(base, `"Кассационная жалоба",sum:2e4,sum_u:5e4`, `"Кассационная жалоба",sum:2e4,sum_u:7e4`, 1))
	s.checkDutyRatesOnce(context.Background())
	mu.Lock()
	defer mu.Unlock()
	if len(notices) != 2 {
		t.Fatalf("notices %q", notices)
	}
}

func TestDutyCheckFreshness(t *testing.T) {
	now := time.Now()
	recent, old := now.Add(-26*time.Hour), now.Add(-48*time.Hour)
	for _, tc := range []struct {
		status string
		at     *time.Time
		want   string
	}{
		{"ok", nil, "stale"}, {"ok", &recent, "ok"}, {"ok", &old, "stale"}, {"check_failed", &recent, "check_failed"}, {"mismatch", &old, "mismatch"},
	} {
		if got := dutyCheck(tc.status, tc.at, now); got != tc.want {
			t.Errorf("%v got %s", tc, got)
		}
	}
}
