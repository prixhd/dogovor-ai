// Package calc computes interest under art. 395 of the Civil Code: per
// period of the Bank of Russia key rate, money in kopecks, rates in basis
// points, integer arithmetic only.
package calc

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Rate is a key rate in effect from a date (basis points: 21.00% = 2100).
type Rate struct {
	From time.Time
	BP   int
}

// Move is a partial payment or an increase of the debt.
type Move struct {
	Date   time.Time
	Amount int64 // kopecks
}

// Input of a calculation; dates are calendar days (UTC midnight).
type Input struct {
	Amount            int64 // kopecks
	From, To          time.Time
	Payments          []Move
	Increases         []Move
	ExcludeMoratorium bool
}

// Period is a stretch with one debt, rate and year length.
type Period struct {
	From, To time.Time
	Days     int
	YearDays int
	BP       int
	Debt     int64
	Interest int64
}

// Result of a calculation.
type Result struct {
	Periods  []Period
	Interest int64
	DebtEnd  int64
}

// Input errors (the server maps them to messages).
var (
	ErrTooEarly  = errors.New("before the first known key rate")
	ErrBadRange  = errors.New("start after end")
	ErrBadAmount = errors.New("bad amount")
	ErrBadMove   = errors.New("bad payment or increase")
)

// MinDate is the first day the calculator handles (art. 395 at the key rate);
// it does not depend on which rates are stored.
var MinDate = time.Date(2016, 8, 1, 0, 0, 0, 0, time.UTC)

// MaxDebt caps the debt including increases (10 bn ₽): keeps the integer
// arithmetic far from overflow.
const MaxDebt int64 = 1_000_000_000_000

// Moratorium on bankruptcy, 01.04.2022 – 01.10.2022 (both inclusive).
var (
	moratoriumFrom = time.Date(2022, 4, 1, 0, 0, 0, 0, time.UTC)
	moratoriumTo   = time.Date(2022, 10, 1, 0, 0, 0, 0, time.UTC)
)

const day = 24 * time.Hour

// ParseRates reads knowledge/key-rates.json ({"rates":[{"from","rate"}]}).
func ParseRates(b []byte) ([]Rate, error) {
	var f struct {
		Rates []struct{ From, Rate string } `json:"rates"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	out := make([]Rate, 0, len(f.Rates))
	for _, r := range f.Rates {
		t, err := time.Parse("2006-01-02", r.From)
		if err != nil {
			return nil, err
		}
		bp, err := ParseBP(r.Rate)
		if err != nil {
			return nil, err
		}
		out = append(out, Rate{From: t, BP: bp})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].From.Before(out[j].From) })
	return out, nil
}

var bpRe = regexp.MustCompile(`^[0-9]{1,3}(\.[0-9]{1,2})?$`)

// ParseBP turns "21.00" or "7,5" into basis points (2100, 750); digits only.
func ParseBP(s string) (int, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	if !bpRe.MatchString(s) {
		return 0, fmt.Errorf("rate %q", s)
	}
	whole, frac, _ := strings.Cut(s, ".")
	if len(frac) > 2 {
		return 0, fmt.Errorf("rate %q: more than 2 decimals", s)
	}
	frac = (frac + "00")[:2]
	w, err1 := strconv.Atoi(whole)
	f, err2 := strconv.Atoi(frac)
	if err1 != nil || err2 != nil || w < 0 {
		return 0, fmt.Errorf("rate %q", s)
	}
	return w*100 + f, nil
}

// Compute splits the overdue period by rate changes, year boundaries, debt
// changes and the moratorium, and sums the interest rounded per period.
func Compute(in Input, rates []Rate) (Result, error) {
	if in.Amount <= 0 || in.Amount > MaxDebt {
		return Result{}, ErrBadAmount
	}
	total := in.Amount
	for _, m := range in.Increases {
		total += m.Amount
		if m.Amount > MaxDebt || total > MaxDebt {
			return Result{}, ErrBadAmount
		}
	}
	if in.To.Before(in.From) {
		return Result{}, ErrBadRange
	}
	if in.From.Before(MinDate) || len(rates) == 0 || in.From.Before(rates[0].From) {
		return Result{}, ErrTooEarly
	}
	for _, m := range append(append([]Move{}, in.Payments...), in.Increases...) {
		if m.Amount <= 0 || m.Date.Before(in.From) || m.Date.After(in.To) {
			return Result{}, ErrBadMove
		}
	}

	// Boundaries: days where something may change. A payment on day D still
	// counts D with the old debt (interest «по день уплаты включительно»), so
	// it changes the debt from D+1; an increase applies from its own day.
	bounds := map[time.Time]bool{in.From: true, in.To.Add(day): true}
	add := func(t time.Time) {
		if t.After(in.From) && !t.After(in.To) {
			bounds[t] = true
		}
	}
	for _, r := range rates {
		add(r.From)
	}
	for y := in.From.Year() + 1; y <= in.To.Year(); y++ {
		add(time.Date(y, 1, 1, 0, 0, 0, 0, time.UTC))
	}
	for _, m := range in.Payments {
		add(m.Date.Add(day))
	}
	for _, m := range in.Increases {
		add(m.Date)
	}
	if in.ExcludeMoratorium {
		add(moratoriumFrom)
		add(moratoriumTo.Add(day))
	}
	points := make([]time.Time, 0, len(bounds))
	for t := range bounds {
		points = append(points, t)
	}
	sort.Slice(points, func(i, j int) bool { return points[i].Before(points[j]) })

	// Debt changes in date order, never below zero: an overpayment is not
	// netted against a later increase. An increase applies on its day, a
	// payment from the next day; on the same effective day increases go first.
	type change struct {
		at     time.Time
		amount int64 // + increase, − payment
	}
	changes := make([]change, 0, len(in.Payments)+len(in.Increases))
	for _, m := range in.Increases {
		changes = append(changes, change{m.Date, m.Amount})
	}
	for _, m := range in.Payments {
		changes = append(changes, change{m.Date.Add(day), -m.Amount})
	}
	sort.SliceStable(changes, func(i, j int) bool {
		if !changes[i].at.Equal(changes[j].at) {
			return changes[i].at.Before(changes[j].at)
		}
		return changes[i].amount > changes[j].amount
	})
	debtOn := func(t time.Time) int64 {
		debt := in.Amount
		for _, c := range changes {
			if c.at.After(t) {
				break
			}
			debt = max(debt+c.amount, 0)
		}
		return debt
	}
	var res Result
	for i := 0; i+1 < len(points); i++ {
		from, to := points[i], points[i+1].Add(-day)
		debt := debtOn(from)
		if debt == 0 || (in.ExcludeMoratorium && !from.Before(moratoriumFrom) && !to.After(moratoriumTo)) {
			continue
		}
		bp := rateOn(rates, from)
		days := int(to.Sub(from)/day) + 1
		yd := yearDays(from.Year())
		res.Periods = append(res.Periods, Period{From: from, To: to, Days: days, YearDays: yd, BP: bp, Debt: debt, Interest: interest(debt, bp, days, yd)})
	}
	for _, p := range res.Periods {
		res.Interest += p.Interest
	}
	res.DebtEnd = debtOn(in.To.Add(day))
	return res, nil
}

func rateOn(rates []Rate, t time.Time) int {
	bp := rates[0].BP
	for _, r := range rates {
		if r.From.After(t) {
			break
		}
		bp = r.BP
	}
	return bp
}

func yearDays(y int) int {
	if time.Date(y, 12, 31, 0, 0, 0, 0, time.UTC).YearDay() == 366 {
		return 366
	}
	return 365
}

// interest = debt × bp/10000 × days/yearDays, rounded half up to a kopeck.
func interest(debt int64, bp, days, yd int) int64 {
	num := debt * int64(bp) * int64(days)
	den := int64(10000 * yd)
	return (num*2 + den) / (2 * den)
}
