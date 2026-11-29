package server

import (
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/store"
)

type calcResp struct {
	Periods []struct {
		From, To, Rate, Debt, Interest string
		Days, YearDays                 int
	}
	Interest, DebtEnd string
}

func TestCalc395Reference(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	var rates struct {
		Rates           []struct{ From, Rate string }
		Source, Checked string
	}
	c.do("GET", "/calc/rates", nil).JSON(t, &rates)
	if len(rates.Rates) < 50 || rates.Rates[0].From != "2016-08-01" || !strings.Contains(rates.Source, "cbr.ru") || rates.Checked == "" {
		t.Fatalf("rates: %d %+v", len(rates.Rates), rates.Source)
	}

	var res calcResp
	r := c.do("POST", "/calc/395", map[string]any{"amount": "100 000", "from": "2024-01-01", "to": "2024-12-31"})
	r.JSON(t, &res)
	if r.Code != 200 || res.Interest != "17500.01" || len(res.Periods) != 4 || res.Periods[3].Rate != "21.00" || res.Periods[0].YearDays != 366 {
		t.Fatalf("reference: %d %s", r.Code, r.Body)
	}
	r = c.do("POST", "/calc/395", map[string]any{"amount": "100000", "from": "2025-03-01", "to": "2025-03-20", "payments": []map[string]string{{"date": "2025-03-10", "amount": "40000"}}})
	r.JSON(t, &res)
	if res.Interest != "920.55" || res.DebtEnd != "60000.00" {
		t.Fatalf("payment: %s", r.Body)
	}
	if r := c.do("POST", "/calc/395.docx", map[string]any{"amount": "100000", "from": "2024-01-01", "to": "2024-12-31"}); r.Code != 200 || !strings.Contains(r.Header.Get("Content-Type"), "wordprocessingml") {
		t.Fatalf("docx: %d %s", r.Code, r.Body)
	}
	// A narrow no-break space (U+202F) is a valid group separator.
	r = c.do("POST", "/calc/395", map[string]any{"amount": "100\u202f000", "from": "2024-01-01", "to": "2024-12-31"})
	r.JSON(t, &res)
	if res.Interest != "17500.01" {
		t.Fatalf("narrow nbsp: %d %s", r.Code, r.Body)
	}

	for name, body := range map[string]map[string]any{
		"no amount":   {"amount": "", "from": "2024-01-01", "to": "2024-01-31"},
		"too early":   {"amount": "1000", "from": "2015-01-01", "to": "2015-02-01"},
		"bad range":   {"amount": "1000", "from": "2024-02-01", "to": "2024-01-01"},
		"future":      {"amount": "1000", "from": "2024-01-01", "to": "2999-01-01"},
		"bad payment": {"amount": "1000", "from": "2024-01-01", "to": "2024-01-31", "payments": []map[string]string{{"date": "2024-03-01", "amount": "10"}}},
		"signed frac": {"amount": "5.-1", "from": "2024-01-01", "to": "2024-01-31"},
		"plus sign":   {"amount": "+5", "from": "2024-01-01", "to": "2024-01-31"},
		"over max":    {"amount": "10000000000,01", "from": "2024-01-01", "to": "2024-01-31"},
	} {
		r := c.do("POST", "/calc/395", body)
		if r.Code != 400 || !strings.Contains(r.Body, `"message"`) {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
}

func TestAdminKeyRates(t *testing.T) {
	ts, s := newTestServer(t)
	u := newClient(t, ts)
	u.register()
	if r := u.do("POST", "/admin/key-rates", map[string]string{"from": "2026-11-28", "rate": "13,5"}); r.Code != 404 {
		t.Fatalf("not admin: %d", r.Code)
	}
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	for _, bad := range []map[string]string{{"from": "2026-11-28", "rate": "120"}, {"from": "2026-11-28", "rate": "abc"}, {"from": "nope", "rate": "13"}} {
		if r := admin.do("POST", "/admin/key-rates", bad); r.Code != 400 {
			t.Fatalf("bad %v: %d", bad, r.Code)
		}
	}
	t.Cleanup(func() { admin.do("DELETE", "/admin/key-rates/2026-11-28", nil) })
	if r := admin.do("POST", "/admin/key-rates", map[string]string{"from": "2026-11-28", "rate": "13,5"}); r.Code != 200 || !strings.Contains(r.Body, `"rate":"13.50"`) {
		t.Fatalf("add: %d %s", r.Code, r.Body)
	}
	// The same date updates the rate; the calculator uses it at once.
	admin.do("POST", "/admin/key-rates", map[string]string{"from": "2026-11-28", "rate": "13"})
	var res calcResp
	admin.do("POST", "/calc/395", map[string]any{"amount": "1000", "from": "2026-11-28", "to": "2026-11-28"}).JSON(t, &res)
	if len(res.Periods) != 1 || res.Periods[0].Rate != "13.00" {
		t.Fatalf("new rate not used: %+v", res)
	}
	var audit struct {
		Entries []struct{ Action, Target string }
	}
	admin.do("GET", "/admin/audit", nil).JSON(t, &audit)
	found := false
	for _, e := range audit.Entries {
		found = found || (e.Action == "key_rate.set" && e.Target == "2026-11-28")
	}
	if !found {
		t.Fatalf("audit: %+v", audit.Entries[:min(3, len(audit.Entries))])
	}
	// The audit keeps the previous rate.
	found = false
	for _, e := range audit.Entries {
		found = found || (e.Action == "key_rate.set" && e.Target == "2026-11-28")
	}
	var full struct {
		Entries []struct {
			Action, Target string
			Details        map[string]any
		}
	}
	admin.do("GET", "/admin/audit", nil).JSON(t, &full)
	if full.Entries[0].Action != "key_rate.set" || full.Entries[0].Details["previous"] != "13.50" || full.Entries[0].Details["rate"] != "13.00" {
		t.Fatalf("audit previous rate: %+v", full.Entries[0])
	}
	// Dates before 01.08.2016 are refused; the first rate cannot be deleted.
	if r := admin.do("POST", "/admin/key-rates", map[string]string{"from": "2015-01-01", "rate": "17"}); r.Code != 400 {
		t.Fatalf("early date: %d", r.Code)
	}
	if r := admin.do("DELETE", "/admin/key-rates/2016-08-01", nil); r.Code != 400 {
		t.Fatalf("floor row delete: %d", r.Code)
	}
	if r := admin.do("DELETE", "/admin/key-rates/2026-11-28", nil); r.Code != 204 {
		t.Fatalf("delete: %d", r.Code)
	}
	admin.do("GET", "/admin/audit", nil).JSON(t, &full)
	if full.Entries[0].Action != "key_rate.delete" || full.Entries[0].Details["rate"] != "13.00" {
		t.Fatalf("audit delete: %+v", full.Entries[0])
	}
	if r := admin.do("DELETE", "/admin/key-rates/2026-11-28", nil); r.Code != 404 {
		t.Fatalf("delete twice: %d", r.Code)
	}
}
