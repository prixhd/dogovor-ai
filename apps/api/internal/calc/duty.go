package calc

// State duty for a property claim and a court order, by art. 333.19 (courts
// of general jurisdiction, magistrates) and art. 333.21 (arbitration courts)
// of the Tax Code in the edition of 08.09.2024 (Federal Law No. 259-FZ).
// The same scale is in apps/web/src/lib/duty.ts; testdata/duty-cases.json
// checks both, so the chat and the calculator page give the same sums.

import (
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

type dutyBand struct{ upTo, base, over, rate float64 }

type dutyScale struct {
	bands          []dutyBand
	cap, orderCap  float64
	article, label string
}

var dutyScales = map[string]dutyScale{
	"general": {
		bands: []dutyBand{
			{100_000, 4_000, 0, 0},
			{300_000, 4_000, 100_000, 0.03},
			{500_000, 10_000, 300_000, 0.025},
			{1_000_000, 15_000, 500_000, 0.02},
			{3_000_000, 25_000, 1_000_000, 0.01},
			{8_000_000, 45_000, 3_000_000, 0.007},
			{24_000_000, 80_000, 8_000_000, 0.0035},
			{50_000_000, 136_000, 24_000_000, 0.003},
			{100_000_000, 214_000, 50_000_000, 0.002},
			{math.Inf(1), 314_000, 100_000_000, 0.0015},
		},
		cap: 900_000, orderCap: math.Inf(1), article: "ст. 333.19 НК РФ", label: "Суд общей юрисдикции",
	},
	"arbitration": {
		bands: []dutyBand{
			{100_000, 10_000, 0, 0},
			{1_000_000, 10_000, 100_000, 0.05},
			{10_000_000, 55_000, 1_000_000, 0.03},
			{50_000_000, 325_000, 10_000_000, 0.01},
			{math.Inf(1), 725_000, 50_000_000, 0.005},
		},
		cap: 10_000_000, orderCap: 8_000, article: "ст. 333.21 НК РФ", label: "Арбитражный суд",
	},
}

// DutyResult is the duty in whole rubles, the article and how it was counted.
type DutyResult struct {
	Duty    int64  `json:"duty"`
	Article string `json:"article"`
	Formula string `json:"formula"`
}

// rub formats whole rubles as the site does: «1 234 567 ₽» (plain spaces).
func rub(n float64) string {
	s := strconv.FormatInt(int64(math.Round(n)), 10)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String() + " ₽"
}

// Rubles formats whole rubles as the calculator does (for chat texts).
func Rubles(n float64) string { return rub(n) }

// pct formats a rate as the site does: 0.025 → «2,5%».
func pct(r float64) string {
	return strings.Replace(strconv.FormatFloat(math.Round(r*100*1000)/1000, 'f', -1, 64), ".", ",", 1) + "%"
}

// StateDuty computes the duty for court "general" or "arbitration" and kind
// "claim" (a property claim) or "order" (a court order).
func StateDuty(court, kind string, amount float64) (DutyResult, error) {
	s, ok := dutyScales[court]
	if !ok || (kind != "claim" && kind != "order") {
		return DutyResult{}, errors.New("unknown court or document kind")
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return DutyResult{}, errors.New("Цена иска должна быть больше нуля")
	}
	var band dutyBand
	for _, b := range s.bands {
		if amount <= b.upTo {
			band = b
			break
		}
	}
	claim := band.base + band.rate*(amount-band.over)
	formula := fmt.Sprintf("%s (цена иска до %s)", rub(band.base), rub(band.upTo))
	if band.rate != 0 {
		formula = fmt.Sprintf("%s + %s от суммы свыше %s", rub(band.base), pct(band.rate), rub(band.over))
	}
	if claim > s.cap {
		claim = s.cap
		formula += ", но не более " + rub(s.cap)
	}
	if kind == "claim" {
		return DutyResult{Duty: int64(math.Round(claim)), Article: s.article, Formula: formula}, nil
	}
	order := claim / 2
	orderFormula := "50% от пошлины за иск (" + formula + ")"
	if order > s.orderCap {
		order = s.orderCap
		orderFormula += ", но не более " + rub(s.orderCap)
	}
	return DutyResult{Duty: int64(math.Round(order)), Article: s.article, Formula: orderFormula}, nil
}

// DutyQuery is what a chat question about the duty names. Court is "" when
// the question does not say which court (both sums are shown then).
type DutyQuery struct {
	Amount    float64
	Court     string
	Kind      string
	HasAmount bool
}

// DutyCourtResult is the duty in one court.
type DutyCourtResult struct {
	Court string `json:"court"`
	Label string `json:"label"`
	DutyResult
}

var (
	dutyWordRe = regexp.MustCompile(`(?i)пошлин`)
	// A number with optional thousands groups and a decimal part, then an
	// optional unit. Whether it is an amount is decided in parseAmount.
	amountRe  = regexp.MustCompile(`(?i)(\d{1,3}(?:[ \x{00a0}\x{202f}]\d{3})+|\d+)(?:[.,](\d+))?\s*(млрд\.?|миллиард\p{L}*|млн\.?|миллион\p{L}*|тыс\p{L}*\.?|т\.\s?р\.?|руб\p{L}*\.?|р\.|₽)?`)
	arbitrRe  = regexp.MustCompile(`(?i)арбитраж`)
	generalRe = regexp.MustCompile(`(?i)общей\s+юрисдикц|районн|миров`)
	orderRe   = regexp.MustCompile(`(?i)приказ`)
)

// parseAmount returns the last amount of money in a text. A number counts
// with a unit («руб», «₽», «тыс», «млн»), with thousands groups («500 000») or
// from 10 000 up, so article numbers, years and clause numbers do not.
func parseAmount(text string) (float64, bool) {
	found, amount := false, 0.0
	for _, m := range amountRe.FindAllStringSubmatchIndex(text, -1) {
		if m[0] > 0 && strings.ContainsAny(text[m[0]-1:m[0]], "0123456789.,") {
			continue // the tail of another number («333.19»)
		}
		whole := strings.NewReplacer(" ", "", " ", "", " ", "").Replace(text[m[2]:m[3]])
		v, err := strconv.ParseFloat(whole, 64)
		if err != nil {
			continue
		}
		grouped := len(whole) != m[3]-m[2]
		if m[4] >= 0 {
			frac, _ := strconv.ParseFloat("0."+text[m[4]:m[5]], 64)
			v += frac
		}
		unit := ""
		if m[6] >= 0 {
			unit = strings.ToLower(text[m[6]:m[7]])
		}
		switch {
		case strings.HasPrefix(unit, "млрд"), strings.HasPrefix(unit, "миллиард"):
			v *= 1e9
		case strings.HasPrefix(unit, "млн"), strings.HasPrefix(unit, "миллион"):
			v *= 1e6
		case strings.HasPrefix(unit, "тыс"), strings.HasPrefix(unit, "т."):
			v *= 1e3
		case unit == "" && !grouped && v < 10_000:
			continue
		}
		if v > 0 {
			found, amount = true, v
		}
	}
	return amount, found
}

// ParseDutyQuestion reads the user's recent messages (oldest first): a
// question about the duty in one of the last three, the amount from the
// latest of them that names one, the court and the kind from any of them.
func ParseDutyQuestion(userTexts []string) (DutyQuery, bool) {
	recent := userTexts
	if len(recent) > 3 {
		recent = recent[len(recent)-3:]
	}
	all := strings.Join(recent, "\n")
	if !dutyWordRe.MatchString(all) {
		return DutyQuery{}, false
	}
	q := DutyQuery{Kind: "claim"}
	if orderRe.MatchString(all) {
		q.Kind = "order"
	}
	switch {
	case arbitrRe.MatchString(all):
		q.Court = "arbitration"
	case generalRe.MatchString(all):
		q.Court = "general"
	}
	for i := len(recent) - 1; i >= 0; i-- {
		if v, ok := parseAmount(recent[i]); ok {
			q.Amount, q.HasAmount = v, true
			break
		}
	}
	return q, true
}

// Results gives the duty in the named court, or in both when none is named;
// nil without an amount.
func (q DutyQuery) Results() []DutyCourtResult {
	if !q.HasAmount {
		return nil
	}
	courts := []string{"general", "arbitration"}
	if q.Court != "" {
		courts = []string{q.Court}
	}
	var out []DutyCourtResult
	for _, c := range courts {
		r, err := StateDuty(c, q.Kind, q.Amount)
		if err != nil {
			return nil
		}
		out = append(out, DutyCourtResult{Court: c, Label: dutyScales[c].label, DutyResult: r})
	}
	return out
}

// CalculatorHref opens the calculator page with this question's values.
func (q DutyQuery) CalculatorHref() string {
	court := q.Court
	if court == "" {
		court = "general"
	}
	amount := strconv.FormatInt(int64(math.Round(q.Amount)), 10)
	return "/calculator?tab=duty&amount=" + amount + "&court=" + url.QueryEscape(court) + "&kind=" + url.QueryEscape(q.Kind)
}
