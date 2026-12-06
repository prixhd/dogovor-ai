package calc

// State duty by art. 333.19 (courts of general jurisdiction, magistrates)
// and art. 333.21 (arbitration courts) of the Tax Code. The rates are data
// (DutyRates, stored in the database and checked daily against the
// arbitration court's calculator, msk.arbitr.ru/process/duty/calc, whose
// kinds we follow). apps/web/src/lib/duty.ts counts the same way;
// testdata/duty-cases.json checks both with the seed rates, so the chat
// and the calculator page give the same sums.

import (
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// DutyBand: amounts up to UpTo (nil: no upper bound) pay Base plus Rate of
// the part over Over.
type DutyBand struct {
	UpTo *float64 `json:"upTo"`
	Base float64  `json:"base"`
	Over float64  `json:"over"`
	Rate float64  `json:"rate"`
}

// DutyScale is one court's scale: the claim bands, the cap on a claim, and
// the court order (OrderShare of the claim's duty, at least OrderFloor) and
// writ (WritShare) shares.
type DutyScale struct {
	Bands      []DutyBand `json:"bands"`
	Cap        float64    `json:"cap"`
	OrderFloor float64    `json:"orderFloor"`
	OrderShare float64    `json:"orderShare"`
	WritShare  float64    `json:"writShare"`
}

// DutyRates are the rates the calculator counts by. They live in the
// database (duty_rates) and are checked daily against the arbitration
// court's own calculator; rates_default.json is the seed (the same JSON
// the migration inserts, and the web tests read).
type DutyRates struct {
	General     DutyScale `json:"general"`
	Arbitration DutyScale `json:"arbitration"`
	// Fixed: the rate by who files ("person", "org") for kinds that do not
	// depend on a sum (art. 333.21 subp. 4, 19, 20, 21).
	Fixed map[string]map[string]float64 `json:"fixed"`
}

// FixedKinds are the arbitration kinds with a fixed rate.
var FixedKinds = []string{"appeal", "cassation", "supreme", "nonproperty"}

//go:embed rates_default.json
var defaultRatesJSON []byte

// DefaultDutyRates returns a fresh copy of the seed rates (the edition of
// 08.09.2024, Federal Law No. 259-FZ).
func DefaultDutyRates() DutyRates {
	var r DutyRates
	if err := json.Unmarshal(defaultRatesJSON, &r); err != nil {
		panic("calc: rates_default.json: " + err.Error())
	}
	return r
}

// Validate checks that a scale is one piece: bands follow each other from
// zero, each starts with the sum the previous one ends at (to the ruble),
// only the last is unbounded, and the shares and rates are sane. A scale
// read from a court's page that fails this was misread.
func (s DutyScale) Validate() error {
	if len(s.Bands) < 2 {
		return errors.New("fewer than two bands")
	}
	if s.Bands[0].Over != 0 || s.Bands[0].Rate != 0 || s.Bands[0].Base <= 0 {
		return errors.New("the first band is not a fixed sum from zero")
	}
	for i, b := range s.Bands {
		last := i == len(s.Bands)-1
		if (b.UpTo == nil) != last {
			return fmt.Errorf("band %d: only the last band is unbounded", i+1)
		}
		if b.Rate < 0 || b.Rate >= 1 || math.IsNaN(b.Rate) {
			return fmt.Errorf("band %d: rate %v", i+1, b.Rate)
		}
		if i > 0 && b.Rate == 0 {
			return fmt.Errorf("band %d: no rate", i+1)
		}
		if !last && *b.UpTo <= b.Over {
			return fmt.Errorf("band %d: ends before it starts", i+1)
		}
		if i == 0 {
			continue
		}
		prev := s.Bands[i-1]
		if b.Over != *prev.UpTo {
			return fmt.Errorf("band %d does not start where band %d ends", i+1, i)
		}
		if math.Abs(prev.Base+prev.Rate*(*prev.UpTo-prev.Over)-b.Base) > 1 {
			return fmt.Errorf("band %d does not start with the sum band %d ends at", i+1, i)
		}
	}
	if s.Cap <= s.Bands[0].Base || s.OrderFloor < 0 {
		return errors.New("bad cap or court order floor")
	}
	if s.OrderShare <= 0 || s.OrderShare > 1 || s.WritShare <= 0 || s.WritShare > 1 {
		return errors.New("bad court order or writ share")
	}
	return nil
}

// Validate checks both scales and that every fixed rate is there.
func (r DutyRates) Validate() error {
	if err := r.General.Validate(); err != nil {
		return fmt.Errorf("general: %w", err)
	}
	if err := r.Arbitration.Validate(); err != nil {
		return fmt.Errorf("arbitration: %w", err)
	}
	return validateFixed(r.Fixed)
}

func validateFixed(f map[string]map[string]float64) error {
	for _, k := range FixedKinds {
		if f[k]["person"] <= 0 || f[k]["org"] <= 0 {
			return fmt.Errorf("no fixed rate for %s", k)
		}
	}
	return nil
}

func (r DutyRates) scale(court string) (DutyScale, bool) {
	switch court {
	case "general":
		return r.General, true
	case "arbitration":
		return r.Arbitration, true
	}
	return DutyScale{}, false
}

var dutyCourts = map[string]struct{ article, label string }{
	"general":     {"ст. 333.19 НК РФ", "Суд общей юрисдикции"},
	"arbitration": {"ст. 333.21 НК РФ", "Арбитражный суд"},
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

// StateDuty computes the duty by rates for court "general" or
// "arbitration". Both courts know kind "claim" (a property claim) and
// "order" (a court order); arbitration also "writ" and "arbitral" (counted
// from the sum) and "appeal", "cassation", "supreme", "nonproperty" (a
// fixed rate by party, "person" or "org"; amount is ignored).
func StateDuty(rates DutyRates, court, kind string, amount float64, party string) (DutyResult, error) {
	s, ok := rates.scale(court)
	if !ok || party != "person" && party != "org" {
		return DutyResult{}, errors.New("unknown court or party")
	}
	article := dutyCourts[court].article
	fixed, isFixed := rates.Fixed[kind]
	isFixed = isFixed && slices.Contains(FixedKinds, kind)
	counted := kind == "claim" || kind == "order" || kind == "writ" || kind == "arbitral"
	if !isFixed && !counted || court == "general" && kind != "claim" && kind != "order" {
		return DutyResult{}, errors.New("unknown document kind for this court")
	}
	if isFixed {
		formula := "фиксированная ставка для физических лиц"
		if party == "org" {
			formula = "фиксированная ставка для организаций"
		}
		return DutyResult{Duty: int64(math.Round(fixed[party])), Article: article, Formula: formula}, nil
	}
	if math.IsNaN(amount) || math.IsInf(amount, 0) || amount <= 0 {
		return DutyResult{}, errors.New("claim amount must be positive")
	}
	if len(s.Bands) == 0 {
		return DutyResult{}, errors.New("no rates")
	}
	band := s.Bands[len(s.Bands)-1]
	for _, b := range s.Bands {
		if b.UpTo != nil && amount <= *b.UpTo {
			band = b
			break
		}
	}
	claim := band.Base + band.Rate*(amount-band.Over)
	var formula string
	switch {
	case band.Rate != 0:
		formula = fmt.Sprintf("%s + %s от суммы свыше %s", rub(band.Base), pct(band.Rate), rub(band.Over))
	case band.UpTo != nil:
		formula = fmt.Sprintf("%s (цена иска до %s)", rub(band.Base), rub(*band.UpTo))
	default:
		formula = rub(band.Base)
	}
	if claim > s.Cap {
		claim = s.Cap
		formula += ", но не более " + rub(s.Cap)
	}
	switch kind {
	case "claim", "arbitral":
		return DutyResult{Duty: int64(math.Round(claim)), Article: article, Formula: formula}, nil
	case "writ":
		return DutyResult{Duty: int64(math.Round(claim * s.WritShare)), Article: article, Formula: pct(s.WritShare) + " от пошлины за иск (" + formula + ")"}, nil
	}
	order := claim * s.OrderShare
	orderFormula := pct(s.OrderShare) + " от пошлины за иск (" + formula + ")"
	if order < s.OrderFloor {
		order = s.OrderFloor
		orderFormula += ", но не менее " + rub(s.OrderFloor)
	}
	return DutyResult{Duty: int64(math.Round(order)), Article: article, Formula: orderFormula}, nil
}

// DutyQuery is what a chat question about the duty names. Court is "" when
// the question does not say which court (both sums are shown then).
type DutyQuery struct {
	Amount    float64
	Court     string
	Kind      string
	HasAmount bool
	// Several: the message names more than one amount; the user is asked
	// for the total claim price instead of a guess.
	Several bool
	// Unsupported: a claim the calculator does not cover (non-property,
	// exempt, an appeal); no sums are named.
	Unsupported bool
}

// DutyCourtResult is the duty in one court.
type DutyCourtResult struct {
	Court string `json:"court"`
	Label string `json:"label"`
	DutyResult
}

var (
	dutyWordRe = regexp.MustCompile(`(?i)пошлин`)
	// The duty must be about court: a registration, customs or notary duty
	// is a different scale.
	courtCtxRe    = regexp.MustCompile(`(?i)суд|иск|приказ|арбитраж|миров|заявлен`)
	notCourtRe    = regexp.MustCompile(`(?i)тамож|регистрац|нотари|паспорт|лиценз|егрн`)
	unsupportedRe = regexp.MustCompile(`(?i)моральн|потребител|трудов|работник|неимуществ|апелляц|кассац|увольнен|развод|алимент|расторжени\p{L}*\s+брак`)
	// A number with optional thousands groups and a decimal part, then an
	// optional unit. Whether it is an amount is decided in parseAmounts.
	amountRe   = regexp.MustCompile(`(?i)(\d{1,3}(?:[ \x{00a0}\x{202f}]\d{3})+|\d+)(?:[.,](\d+))?\s*(млрд\.?|миллиард\p{L}*|млн\.?|миллион\p{L}*|тыс\p{L}*\.?|т\.\s?р\.?|коп\p{L}*\.?|руб\p{L}*\.?|р\.|₽)?`)
	arbitrRe   = regexp.MustCompile(`(?i)арбитраж|(?:^|[^\p{L}\d])[АA]\d{2}-\d+/\d{2,4}`)
	generalRe  = regexp.MustCompile(`(?i)общей\s+юрисдикц|районн|миров`)
	orderRe    = regexp.MustCompile(`(?i)судебн\p{L}*\s+приказ`)
	followUpRe = regexp.MustCompile(`(?i)арбитраж|общей\s+юрисдикц|районн|миров|приказ`)
	// A number right after these words is an identifier, not money.
	idBeforeRe = regexp.MustCompile(`(?i)(?:№|(?:^|[^\p{L}])(?:инн|огрн\p{L}*|кпп|бик|тел\p{L}*|номер\p{L}*|сч[её]т\p{L}*|паспорт\p{L}*|звон\p{L}*))[\s.:]*$`)
	// A number without a unit counts only after one of these words.
	priceWordRe = regexp.MustCompile(`(?i)иск|долг|сумм|цен|взыск|задолж|стоимост|требован|неустойк`)
	// A small number without a unit counts only right after a price word:
	// «долг 5000», «иск на 7000» (not «иск по ст. 333.19 в 2024 году»).
	// A number followed by these is a share, a period or a reference, not money.
	notMoneyAfterRe    = regexp.MustCompile(`(?i)^\s*(?:%|процент|год|лет|г\.|месяц|мес\.|дн|день|сут|недел|час|минут|пункт|п\.|стат|ст\.|раз)`)
	priceRightBeforeRe = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:иск\p{L}*|долг\p{L}*|сумм\p{L}*|цен\p{L}*|задолженност\p{L}*|требовани\p{L}*|неустойк\p{L}*)\s+(?:на\s+|в\s+размере\s+)?$`)
)

// maxClaim keeps sums far inside int64 and the calculator's range.
const maxClaim = 1e12

// lastRunes is the tail of s, at most n runes.
func lastRunes(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		r = r[len(r)-n:]
	}
	return string(r)
}

// parseAmounts returns the distinct amounts of money in a text, in order. A
// number counts with a money unit («руб», «₽», «тыс», «млн»); without one it
// needs a price word («иск», «долг») shortly before it, and right before it
// when it is under 10 000 without thousands groups. A share («1%»), a period
// («3 года»), a year and a reference («пункт», «ст.») never count. Identifiers (№, ИНН, a phone, a case number), kopecks,
// article numbers and years do not count.
func parseAmounts(text string) []float64 {
	var out []float64
	for _, m := range amountRe.FindAllStringSubmatchIndex(text, -1) {
		before := text[:m[0]]
		if before != "" && strings.ContainsAny(before[len(before)-1:], "0123456789.,-/") {
			continue // the tail of another number or a case number
		}
		if m[3] < len(text) && strings.ContainsAny(text[m[3]:m[3]+1], "-/") {
			continue // «123-45-67», «12345/2024»
		}
		if idBeforeRe.MatchString(before) {
			continue
		}
		whole := strings.NewReplacer(" ", "", "\u00a0", "", "\u202f", "").Replace(text[m[2]:m[3]])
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
		case strings.HasPrefix(unit, "коп"):
			continue
		case strings.HasPrefix(unit, "млрд"), strings.HasPrefix(unit, "миллиард"):
			v *= 1e9
		case strings.HasPrefix(unit, "млн"), strings.HasPrefix(unit, "миллион"):
			v *= 1e6
		case strings.HasPrefix(unit, "тыс"), strings.HasPrefix(unit, "т."):
			v *= 1e3
		case unit == "":
			end := m[3]
			if m[5] >= 0 {
				end = m[5]
			}
			if notMoneyAfterRe.MatchString(text[end:]) {
				continue
			}
			if !grouped && v < 10_000 {
				if v >= 1900 && v <= 2100 {
					continue // a year
				}
				if !priceRightBeforeRe.MatchString(lastRunes(before, 30)) {
					continue
				}
			} else if !priceWordRe.MatchString(lastRunes(before, 40)) {
				continue
			}
		}
		if v <= 0 || v > maxClaim || slices.Contains(out, v) {
			continue
		}
		out = append(out, v)
	}
	return out
}

// isFollowUp tells a short reply that only adds an amount or a court
// («500 тысяч», «а если в районный суд?») from a new question.
func isFollowUp(text string) bool {
	return utf8.RuneCountInString(text) <= 60 && (len(parseAmounts(text)) > 0 || followUpRe.MatchString(text))
}

// ParseDutyQuestion reads the user's messages (oldest first). The duty must
// be asked about in the latest one, or in the one before it when the latest
// is a short follow-up. A question without an amount may take it from the
// message before («иск на 500 000» → «а какая пошлина?»). The court and the
// amount come from the newest of those messages that names them.
func ParseDutyQuestion(userTexts []string) (DutyQuery, bool) {
	n := len(userTexts)
	if n == 0 {
		return DutyQuery{}, false
	}
	latest := userTexts[n-1]
	var q DutyQuery
	if dutyWordRe.MatchString(latest) {
		// The question itself decides the topic. A message before it lends
		// the amount, the court and the kind only when it is about a claim
		// too and has no amount the calculator does not cover.
		scope := []string{latest}
		if n >= 2 && len(parseAmounts(latest)) == 0 {
			if prev := userTexts[n-2]; courtCtxRe.MatchString(prev) && !notCourtRe.MatchString(prev) && !unsupportedRe.MatchString(prev) {
				scope = []string{prev, latest}
			}
		}
		if (!courtCtxRe.MatchString(latest) && len(scope) == 1) || notCourtRe.MatchString(latest) {
			return DutyQuery{}, false
		}
		q = dutyFields(scope, latest)
	} else {
		// A short follow-up («500 тысяч», «а если в районный суд?») to a
		// duty question right before it.
		if n < 2 || !dutyWordRe.MatchString(userTexts[n-2]) || !isFollowUp(latest) {
			return DutyQuery{}, false
		}
		scope := userTexts[n-2:]
		all := strings.Join(scope, "\n")
		if !courtCtxRe.MatchString(all) || notCourtRe.MatchString(all) {
			return DutyQuery{}, false
		}
		q = dutyFields(scope, all)
	}
	return q, true
}

// dutyFields reads the kind, the court and the amount from the scope (oldest
// first, the newest naming them wins); topic decides whether the claim is
// one the calculator does not cover.
func dutyFields(scope []string, topic string) DutyQuery {
	all := strings.Join(scope, "\n")
	q := DutyQuery{Kind: "claim"}
	if orderRe.MatchString(all) {
		q.Kind = "order"
	}
	if unsupportedRe.MatchString(topic) {
		return DutyQuery{Kind: q.Kind, Unsupported: true}
	}
	for i := len(scope) - 1; i >= 0 && q.Court == ""; i-- {
		switch {
		case arbitrRe.MatchString(scope[i]):
			q.Court = "arbitration"
		case generalRe.MatchString(scope[i]):
			q.Court = "general"
		}
	}
	for i := len(scope) - 1; i >= 0; i-- {
		if as := parseAmounts(scope[i]); len(as) == 1 {
			q.Amount, q.HasAmount = as[0], true
			break
		} else if len(as) > 1 {
			q.Several = true
			break
		}
	}
	return q
}

// Results gives the duty by rates in the named court, or in both when none
// is named; nil without an amount.
func (q DutyQuery) Results(rates DutyRates) []DutyCourtResult {
	if !q.HasAmount {
		return nil
	}
	courts := []string{"general", "arbitration"}
	if q.Court != "" {
		courts = []string{q.Court}
	}
	var out []DutyCourtResult
	for _, c := range courts {
		r, err := StateDuty(rates, c, q.Kind, q.Amount, "person")
		if err != nil {
			return nil
		}
		out = append(out, DutyCourtResult{Court: c, Label: dutyCourts[c].label, DutyResult: r})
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
