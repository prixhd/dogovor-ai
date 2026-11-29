package calc

import (
	"encoding/json"
	"errors"
	"os"
	"testing"
	"time"
)

// Reference examples: a lawyer checks them against official calculators.

func d(s string) time.Time {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		panic(err)
	}
	return t
}

func rates(t *testing.T) []Rate {
	t.Helper()
	b, err := os.ReadFile("../../../../knowledge/key-rates.json")
	if err != nil {
		t.Fatal(err)
	}
	r, err := ParseRates(b)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

type want struct {
	from, to       string
	days, year, bp int
	debt, interest int64
}

func check(t *testing.T, got Result, periods []want, total, debtEnd int64) {
	t.Helper()
	if len(got.Periods) != len(periods) {
		b, _ := json.Marshal(got.Periods)
		t.Fatalf("periods: got %d, want %d\n%s", len(got.Periods), len(periods), b)
	}
	for i, w := range periods {
		p := got.Periods[i]
		if p.From != d(w.from) || p.To != d(w.to) || p.Days != w.days || p.YearDays != w.year || p.BP != w.bp || p.Debt != w.debt || p.Interest != w.interest {
			t.Errorf("period %d: got %s..%s %d/%d %d %d %d, want %+v", i, p.From.Format("2006-01-02"), p.To.Format("2006-01-02"), p.Days, p.YearDays, p.BP, p.Debt, p.Interest, w)
		}
	}
	if got.Interest != total || got.DebtEnd != debtEnd {
		t.Fatalf("total %d (want %d), debt end %d (want %d)", got.Interest, total, got.DebtEnd, debtEnd)
	}
}

func TestYear2024FourRates(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2024-01-01"), To: d("2024-12-31")}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2024-01-01", "2024-07-28", 210, 366, 1600, 10_000_000, 918_033},
		{"2024-07-29", "2024-09-15", 49, 366, 1800, 10_000_000, 240_984},
		{"2024-09-16", "2024-10-27", 42, 366, 1900, 10_000_000, 218_033},
		{"2024-10-28", "2024-12-31", 65, 366, 2100, 10_000_000, 372_951},
	}, 1_750_001, 10_000_000)
}

func TestYearBoundarySplitsDivisor(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2023-12-20"), To: d("2024-01-15")}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2023-12-20", "2023-12-31", 12, 365, 1600, 10_000_000, 52_603},
		{"2024-01-01", "2024-01-15", 15, 366, 1600, 10_000_000, 65_574},
	}, 118_177, 10_000_000)
}

func TestPartialPaymentCountsThePaymentDay(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2025-03-01"), To: d("2025-03-20"), Payments: []Move{{Date: d("2025-03-10"), Amount: 4_000_000}}}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2025-03-01", "2025-03-10", 10, 365, 2100, 10_000_000, 57_534},
		{"2025-03-11", "2025-03-20", 10, 365, 2100, 6_000_000, 34_521},
	}, 92_055, 6_000_000)
}

func TestIncreaseStartsOnItsDay(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2025-03-01"), To: d("2025-03-20"), Increases: []Move{{Date: d("2025-03-15"), Amount: 5_000_000}}}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2025-03-01", "2025-03-14", 14, 365, 2100, 10_000_000, 80_548},
		{"2025-03-15", "2025-03-20", 6, 365, 2100, 15_000_000, 51_781},
	}, 132_329, 15_000_000)
}

func TestOverpaymentStopsInterest(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2025-03-01"), To: d("2025-03-20"), Payments: []Move{{Date: d("2025-03-10"), Amount: 15_000_000}}}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{{"2025-03-01", "2025-03-10", 10, 365, 2100, 10_000_000, 57_534}}, 57_534, 0)
}

func TestMoratoriumExcluded(t *testing.T) {
	r, err := Compute(Input{Amount: 10_000_000, From: d("2022-03-20"), To: d("2022-10-10"), ExcludeMoratorium: true}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Periods) != 2 || r.Periods[0].To != d("2022-03-31") || r.Periods[1].From != d("2022-10-02") {
		t.Fatalf("moratorium periods: %+v", r.Periods)
	}
}

func TestInvalidInput(t *testing.T) {
	rs := rates(t)
	cases := map[string]struct {
		in   Input
		want error
	}{
		"too early":    {Input{Amount: 100, From: d("2016-07-31"), To: d("2016-08-10")}, ErrTooEarly},
		"bad range":    {Input{Amount: 100, From: d("2024-02-01"), To: d("2024-01-01")}, ErrBadRange},
		"zero amount":  {Input{Amount: 0, From: d("2024-01-01"), To: d("2024-01-02")}, ErrBadAmount},
		"move outside": {Input{Amount: 100, From: d("2024-01-01"), To: d("2024-01-31"), Payments: []Move{{Date: d("2024-02-05"), Amount: 1}}}, ErrBadMove},
		"zero move":    {Input{Amount: 100, From: d("2024-01-01"), To: d("2024-01-31"), Increases: []Move{{Date: d("2024-01-05"), Amount: 0}}}, ErrBadMove},
	}
	for name, c := range cases {
		if _, err := Compute(c.in, rs); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestOverpaymentThenIncrease(t *testing.T) {
	// Debt 100 000, overpaid by 150 000 on 05.03, then a new 100 000 on 10.03:
	// the debt stays at zero after the overpayment, the increase is a new debt.
	r, err := Compute(Input{Amount: 10_000_000, From: d("2025-03-01"), To: d("2025-03-20"),
		Payments:  []Move{{Date: d("2025-03-05"), Amount: 15_000_000}},
		Increases: []Move{{Date: d("2025-03-10"), Amount: 10_000_000}}}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	if r.DebtEnd != 10_000_000 || len(r.Periods) != 2 || r.Periods[1].Debt != 10_000_000 || r.Periods[1].From != d("2025-03-10") {
		t.Fatalf("overpayment then increase: %+v", r)
	}
}

func TestPaymentOnRateChangeAndLastDay(t *testing.T) {
	// 21% until 08.06.2025, 20% from 09.06.2025.
	r, err := Compute(Input{Amount: 10_000_000, From: d("2025-06-05"), To: d("2025-06-12"),
		Payments: []Move{{Date: d("2025-06-09"), Amount: 4_000_000}, {Date: d("2025-06-12"), Amount: 1_000_000}}}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2025-06-05", "2025-06-08", 4, 365, 2100, 10_000_000, 23_014},
		{"2025-06-09", "2025-06-09", 1, 365, 2000, 10_000_000, 5_479},
		{"2025-06-10", "2025-06-12", 3, 365, 2000, 6_000_000, 9_863},
	}, 38_356, 5_000_000)
}

func TestMoratoriumAmounts(t *testing.T) {
	// 31.03.2022 (20%) and 02.10.2022 (7.5%) stay; the moratorium days go.
	r, err := Compute(Input{Amount: 10_000_000, From: d("2022-03-31"), To: d("2022-10-02"), ExcludeMoratorium: true}, rates(t))
	if err != nil {
		t.Fatal(err)
	}
	check(t, r, []want{
		{"2022-03-31", "2022-03-31", 1, 365, 2000, 10_000_000, 5_479},
		{"2022-10-02", "2022-10-02", 1, 365, 750, 10_000_000, 2_055},
	}, 7_534, 10_000_000)
}

func TestFirstDayAndLimits(t *testing.T) {
	rs := rates(t)
	r, err := Compute(Input{Amount: 10_000_000, From: d("2016-08-01"), To: d("2016-08-01")}, rs)
	if err != nil || len(r.Periods) != 1 || r.Periods[0].BP != 1050 || r.Periods[0].YearDays != 366 {
		t.Fatalf("first day: %v %+v", err, r)
	}
	// The floor does not depend on the stored rates: an earlier rate in the
	// table does not make pre-August-2016 periods computable.
	early := append([]Rate{{From: d("2015-01-01"), BP: 1700}}, rs...)
	if _, err := Compute(Input{Amount: 100, From: d("2016-07-31"), To: d("2016-08-02")}, early); !errors.Is(err, ErrTooEarly) {
		t.Fatalf("floor: %v", err)
	}
	// The total debt (amount + increases) is capped: no overflow.
	big := Input{Amount: MaxDebt, From: d("2024-01-01"), To: d("2024-12-31"), Increases: []Move{{Date: d("2024-06-01"), Amount: 1}}}
	if _, err := Compute(big, rs); !errors.Is(err, ErrBadAmount) {
		t.Fatalf("over the cap: %v", err)
	}
	r, err = Compute(Input{Amount: MaxDebt, From: d("2024-01-01"), To: d("2024-12-31")}, rs)
	if err != nil || r.Interest <= 0 {
		t.Fatalf("at the cap: %v %d", err, r.Interest)
	}
}
