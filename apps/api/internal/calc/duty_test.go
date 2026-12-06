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
		Court, Kind, Party, Article, Formula string
		Amount                               float64
		Duty                                 int64
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	if len(cases) < 80 {
		t.Fatalf("only %d cases", len(cases))
	}
	for _, c := range cases {
		got, err := StateDuty(DefaultDutyRates(), c.Court, c.Kind, c.Amount, c.Party)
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
	}{{"general", "claim", 0}, {"general", "claim", -5}, {"moon", "claim", 100}, {"general", "appeal", 100}, {"arbitration", "writ", 0}, {"arbitration", "moon", 100}} {
		if _, err := StateDuty(DefaultDutyRates(), tc.court, tc.kind, tc.amount, "person"); err == nil {
			t.Errorf("%+v: no error", tc)
		}
	}
	if _, err := StateDuty(DefaultDutyRates(), "arbitration", "appeal", 0, "nobody"); err == nil {
		t.Error("unknown party: no error")
	}
}

// Courts of general jurisdiction keep the claim and the court order only.
func TestStateDutyGeneralRejectsArbitrationKinds(t *testing.T) {
	for _, k := range []string{"appeal", "cassation", "supreme", "writ", "arbitral", "nonproperty"} {
		if _, err := StateDuty(DefaultDutyRates(), "general", k, 100_000, "person"); err == nil {
			t.Errorf("general %s: no error", k)
		}
	}
}

func TestParseDutyQuestion(t *testing.T) {
	claim := func(amount float64, court string) DutyQuery {
		return DutyQuery{Amount: amount, Court: court, Kind: "claim", HasAmount: amount > 0}
	}
	cases := []struct {
		name  string
		texts []string
		ok    bool
		want  DutyQuery
	}{
		{"amount in rubles, court not named", []string{"Какая госпошлина за иск на 500 000 рублей?"}, true, claim(500000, "")},
		{"millions with a comma, arbitration", []string{"Пошлина за иск на 1,5 млн в арбитраж"}, true, claim(1500000, "arbitration")},
		{"thousands, court order", []string{"сколько пошлина за судебный приказ на 300 тыс. руб"}, true, DutyQuery{Amount: 300000, Kind: "order", HasAmount: true}},
		{"ruble sign, magistrate", []string{"госпошлина мировому судье, долг 80000₽"}, true, claim(80000, "general")},
		{"a bare number after a price word", []string{"госпошлина в суд если долг 250000"}, true, claim(250000, "")},
		{"article and year are not an amount", []string{"Пошлина за иск по ст. 333.19 НК РФ в 2024 году, пункт 3"}, true, claim(0, "")},
		{"a phone is not an amount", []string{"госпошлина за иск, мой номер [телефон скрыт]"}, true, claim(0, "")},
		{"a case number is not an amount", []string{"госпошлина за иск по делу А40-123456/2024"}, true, claim(0, "arbitration")},
		{"a contract number is not an amount", []string{"пошлина за иск по договору № 12345"}, true, claim(0, "")},
		{"an INN is not an amount", []string{"пошлина за иск к ООО, ИНН 7701234567"}, true, claim(0, "")},
		{"a bare phone-like number is not an amount", []string{"пошлина за иск, звоните 9991234567"}, true, claim(0, "")},
		{"kopecks are not rubles", []string{"пошлина за иск 50000 копеек"}, true, claim(0, "")},
		{"two amounts: ask for the total", []string{"госпошлина за иск: долг 500 000 и неустойка 50 000 рублей"}, true, DutyQuery{Kind: "claim", Several: true}},
		{"a huge amount is not taken", []string{"госпошлина за иск на 99999999999999 рублей"}, true, claim(0, "")},
		{"amount in the next message", []string{"Какая госпошлина за иск?", "500 тысяч"}, true, claim(500000, "")},
		{"the latest amount wins", []string{"госпошлина за иск 100 000 рублей", "а если 2 млн?"}, true, claim(2000000, "")},
		{"the court of the latest message wins", []string{"госпошлина за иск 500 000 рублей в арбитраж", "а если в районный суд?"}, true, claim(500000, "general")},
		{"a small bare amount right after a price word", []string{"госпошлина за иск, долг 5000"}, true, claim(5000, "")},
		{"a small bare amount after «иск на»", []string{"пошлина за иск на 7000"}, true, claim(7000, "")},
		{"the amount from the message before the question", []string{"иск в арбитраж на 500 000 рублей", "а какая госпошлина?"}, true, claim(500000, "arbitration")},
		{"the latest amount beats the earlier one", []string{"иск на 500 000 рублей", "госпошлина за иск на 1 млн?"}, true, claim(1000000, "")},
		{"a year after a price word is not an amount", []string{"госпошлина за иск 2024 года"}, true, claim(0, "")},
		{"a period after a price word is not an amount", []string{"иск на 3 года аренды, какая пошлина?"}, true, claim(0, "")},
		{"months are not an amount", []string{"пошлина за иск, долг 3 месяца"}, true, claim(0, "")},
		{"a percentage is not a second amount", []string{"госпошлина за иск на 500 000 рублей, неустойка 1% в день"}, true, claim(500000, "")},
		{"a decimal percentage is not an amount", []string{"госпошлина за иск о взыскании неустойки 0,1% за день"}, true, claim(0, "")},
		{"an unrelated message before does not make it special", []string{"Как составить трудовой договор?", "Какая госпошлина за иск о взыскании долга?"}, true, claim(0, "")},
		{"a registration before does not drop the question", []string{"Нужна регистрация ООО", "госпошлина за иск?"}, true, claim(0, "")},
		{"a price outside court before is not the claim", []string{"Купил квартиру за 5 млн", "госпошлина за иск о взыскании ущерба?"}, true, claim(0, "")},
		{"a special case before lends no amount", []string{"иск о компенсации морального вреда 100 000 рублей", "госпошлина за иск о долге?"}, true, claim(0, "")},
		{"a court order before lends its kind", []string{"судебный приказ на 300 тыс. руб", "а какая пошлина?"}, true, DutyQuery{Amount: 300000, Kind: "order", HasAmount: true}},
		{"not about the duty", []string{"Как взыскать долг 500 000 рублей?"}, false, DutyQuery{}},
		{"an unrelated follow-up drops the duty", []string{"госпошлина за иск 500 000 рублей?", "Составь претензию должнику"}, false, DutyQuery{}},
		{"the duty question is too far back", []string{"госпошлина?", "ок", "на 500 000 рублей"}, false, DutyQuery{}},
		{"a duty outside court", []string{"Какая госпошлина за регистрацию ИП?"}, false, DutyQuery{}},
		{"property registration", []string{"пошлина за регистрацию квартиры 3 млн"}, false, DutyQuery{}},
		{"customs duty", []string{"таможенная пошлина на машину 2 млн"}, false, DutyQuery{}},
		{"a dismissal order is not a court order", []string{"госпошлина за иск об оспаривании приказа об увольнении, 300 тыс."}, true, DutyQuery{Kind: "claim", Unsupported: true}},
		{"moral damages are not a property claim", []string{"госпошлина за иск о компенсации морального вреда 100 000 рублей"}, true, DutyQuery{Kind: "claim", Unsupported: true}},
		{"consumers are exempt", []string{"госпошлина за иск о защите прав потребителей на 200 000 рублей"}, true, DutyQuery{Kind: "claim", Unsupported: true}},
		{"appeals are not counted", []string{"госпошлина за апелляционную жалобу, иск был на 500 000 рублей"}, true, DutyQuery{Kind: "claim", Unsupported: true}},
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
	rs := q.Results(DefaultDutyRates())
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
	if rs := q.Results(DefaultDutyRates()); len(rs) != 1 || rs[0].Duty != 30000 {
		t.Fatalf("one court when named: %+v", rs)
	}
	if h := q.CalculatorHref(); h != "/calculator?tab=duty&amount=500000&court=arbitration&kind=claim" {
		t.Fatalf("href %q", h)
	}
	if rs := (DutyQuery{Kind: "claim"}).Results(DefaultDutyRates()); rs != nil {
		t.Fatalf("no amount, no results: %+v", rs)
	}
}

// Rates come from the caller (the database): a changed scale changes the sum
// and the formula, with nothing in the code.
func TestStateDutyUsesGivenRates(t *testing.T) {
	r := DefaultDutyRates()
	r.Arbitration.Bands[1].Rate = 0.06
	r.Arbitration.Bands[2].Base = 64_000
	r.Arbitration.Bands[3].Base = 334_000
	r.Arbitration.Bands[4].Base = 734_000
	r.Fixed["appeal"]["org"] = 35_000
	r.Arbitration.OrderShare, r.Arbitration.OrderFloor = 0.4, 9_000
	got, err := StateDuty(r, "arbitration", "claim", 500_000, "person")
	if err != nil || got.Duty != 34_000 || got.Formula != "10 000 ₽ + 6% от суммы свыше 100 000 ₽" {
		t.Fatalf("claim: %+v %v", got, err)
	}
	if got, _ := StateDuty(r, "arbitration", "appeal", 0, "org"); got.Duty != 35_000 {
		t.Fatalf("appeal: %+v", got)
	}
	if got, _ := StateDuty(r, "arbitration", "order", 50_000, "person"); got.Duty != 9_000 || got.Formula != "40% от пошлины за иск (10 000 ₽ (цена иска до 100 000 ₽)), но не менее 9 000 ₽" {
		t.Fatalf("order: %+v", got)
	}
	if err := r.Validate(); err != nil {
		t.Fatalf("a consistent changed scale is valid: %v", err)
	}
	if got, _ := StateDuty(DefaultDutyRates(), "arbitration", "claim", 500_000, "person"); got.Duty != 30_000 {
		t.Fatalf("the defaults are a fresh copy each time: %+v", got)
	}
}

func TestDutyRatesValidate(t *testing.T) {
	if err := DefaultDutyRates().Validate(); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	for name, spoil := range map[string]func(r *DutyRates){
		"a gap between bands":     func(r *DutyRates) { r.Arbitration.Bands[2].Over = 2_000_000 },
		"a jump in the sum":       func(r *DutyRates) { r.Arbitration.Bands[2].Base = 60_000 },
		"bands going down":        func(r *DutyRates) { u := 50_000.0; r.Arbitration.Bands[1].UpTo = &u },
		"a bounded last band":     func(r *DutyRates) { u := 1e12; r.Arbitration.Bands[4].UpTo = &u },
		"an unbounded middle":     func(r *DutyRates) { r.General.Bands[3].UpTo = nil },
		"a rate of 300%":          func(r *DutyRates) { r.General.Bands[1].Rate = 3 },
		"one band only":           func(r *DutyRates) { r.Arbitration.Bands = r.Arbitration.Bands[4:] },
		"no cap":                  func(r *DutyRates) { r.Arbitration.Cap = 0 },
		"an order share over 1":   func(r *DutyRates) { r.Arbitration.OrderShare = 1.5 },
		"a missing fixed sum":     func(r *DutyRates) { delete(r.Fixed, "supreme") },
		"a zero fixed sum":        func(r *DutyRates) { r.Fixed["cassation"]["org"] = 0 },
		"a first band from 1 000": func(r *DutyRates) { r.General.Bands[0].Over = 1_000 },
	} {
		r := DefaultDutyRates()
		spoil(&r)
		if err := r.Validate(); err == nil {
			t.Errorf("%s: valid", name)
		}
	}
}
