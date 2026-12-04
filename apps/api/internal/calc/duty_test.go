package calc

import (
	"encoding/json"
	"os"
	"testing"
)

// The same cases check apps/web/src/lib/duty.ts: the chat and the calculator
// page must never disagree on a sum or its formula.
func TestStateDutySharedCases(t *testing.T) {
	raw, err := os.ReadFile("testdata/duty-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Court, Kind, Article, Formula string
		Amount                        float64
		Duty                          int64
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 80 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		got, err := StateDuty(c.Court, c.Kind, c.Amount)
		if err != nil {
			t.Fatalf("%s %s %v: %v", c.Court, c.Kind, c.Amount, err)
		}
		if got.Duty != c.Duty || got.Article != c.Article || got.Formula != c.Formula {
			t.Errorf("%s %s %v:\n got  %d %q %q\n want %d %q %q", c.Court, c.Kind, c.Amount, got.Duty, got.Article, got.Formula, c.Duty, c.Article, c.Formula)
		}
	}
}

func TestStateDutyRejectsBadInput(t *testing.T) {
	for _, tc := range []struct {
		court, kind string
		amount      float64
	}{{"general", "claim", 0}, {"general", "claim", -5}, {"moon", "claim", 100}, {"general", "appeal", 100}} {
		if _, err := StateDuty(tc.court, tc.kind, tc.amount); err == nil {
			t.Errorf("%+v: no error", tc)
		}
	}
}

func TestParseDutyQuestion(t *testing.T) {
	cases := []struct {
		name  string
		texts []string
		ok    bool
		want  DutyQuery
	}{
		{"amount in rubles, court not named", []string{"Какая госпошлина за иск на 500 000 рублей?"}, true, DutyQuery{Amount: 500000, Kind: "claim", HasAmount: true}},
		{"millions with a comma, arbitration", []string{"Пошлина за иск на 1,5 млн в арбитраж"}, true, DutyQuery{Amount: 1500000, Court: "arbitration", Kind: "claim", HasAmount: true}},
		{"thousands, court order", []string{"сколько пошлина за судебный приказ на 300 тыс. руб"}, true, DutyQuery{Amount: 300000, Kind: "order", HasAmount: true}},
		{"ruble sign, magistrate", []string{"госпошлина мировому судье, долг 80000₽"}, true, DutyQuery{Amount: 80000, Court: "general", Kind: "claim", HasAmount: true}},
		{"a bare big number", []string{"госпошлина если долг 250000"}, true, DutyQuery{Amount: 250000, Kind: "claim", HasAmount: true}},
		{"article and year are not an amount", []string{"Пошлина по ст. 333.19 НК РФ в 2024 году, пункт 3"}, true, DutyQuery{Kind: "claim"}},
		{"a phone is not an amount", []string{"госпошлина, мой номер [телефон скрыт]"}, true, DutyQuery{Kind: "claim"}},
		{"amount in the next message", []string{"Какая госпошлина за иск?", "500 тысяч"}, true, DutyQuery{Amount: 500000, Kind: "claim", HasAmount: true}},
		{"the latest amount wins", []string{"госпошлина за 100 000 рублей", "а если 2 млн?"}, true, DutyQuery{Amount: 2000000, Kind: "claim", HasAmount: true}},
		{"not about the duty", []string{"Как взыскать долг 500 000 рублей?"}, false, DutyQuery{}},
		{"the duty question is too far back", []string{"госпошлина?", "ок", "спасибо", "а договор займа?", "на 500 000 рублей"}, false, DutyQuery{}},
	}
	for _, c := range cases {
		got, ok := ParseDutyQuestion(c.texts)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("%s: got %+v %v, want %+v %v", c.name, got, ok, c.want, c.ok)
		}
	}
}

func TestDutyQueryResultsAndLink(t *testing.T) {
	q := DutyQuery{Amount: 500000, Kind: "claim", HasAmount: true}
	rs := q.Results()
	if len(rs) != 2 || rs[0].Court != "general" || rs[0].Duty != 15000 || rs[1].Court != "arbitration" || rs[1].Duty != 30000 {
		t.Fatalf("both courts when the court is not named: %+v", rs)
	}
	if rs[0].Label != "Суд общей юрисдикции" || rs[1].Label != "Арбитражный суд" {
		t.Fatalf("labels: %+v", rs)
	}
	if h := q.CalculatorHref(); h != "/calculator?tab=duty&amount=500000&court=general&kind=claim" {
		t.Fatalf("href %q", h)
	}
	q.Court = "arbitration"
	if rs := q.Results(); len(rs) != 1 || rs[0].Duty != 30000 {
		t.Fatalf("one court when named: %+v", rs)
	}
	if h := q.CalculatorHref(); h != "/calculator?tab=duty&amount=500000&court=arbitration&kind=claim" {
		t.Fatalf("href %q", h)
	}
	if rs := (DutyQuery{Kind: "claim"}).Results(); rs != nil {
		t.Fatalf("no amount, no results: %+v", rs)
	}
}
