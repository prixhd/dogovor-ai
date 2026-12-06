package calc

// Reading the state duty rates from the arbitration court's own calculator
// (msk.arbitr.ru/process/duty/calc). The court keeps no rates service: the
// scale and the fixed sums are written into its minified /js/app.js, e.g.
//   t<=1e5?e.calc_value=1e4:t>1e5&&t<=1e6?e.calc_value=1e4+.05*(t-1e5):…
//   t>5e7&&(e.calc_value=Math.min(1e7,725e3+.005*(t-5e7))),
//   2===this.type&&(e.calc_value=Math.max(8e3,.5*e.calc_value)),
//   7===this.type&&(e.calc_value=.3*e.calc_value)
//   types:[{id:3,title:"Апелляционная жалоба, …",sum:1e4,sum_u:3e4},…]
// What is read is untrusted: it must form one consistent scale, and the
// daily check only proposes it to an admin.

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// CourtRates is what the court's calculator tells: the arbitration scale
// and the fixed rates (general courts are not on it).
type CourtRates struct {
	Arbitration DutyScale                     `json:"arbitration"`
	Fixed       map[string]map[string]float64 `json:"fixed"`
}

// Validate checks the scale and that every fixed rate is there.
func (c CourtRates) Validate() error {
	if err := c.Arbitration.Validate(); err != nil {
		return err
	}
	return validateFixed(c.Fixed)
}

const (
	jsVar = `[\w$]+`
	jsNum = `(\d*\.?\d+(?:e\d+)?)`
)

var (
	courtScriptRe = regexp.MustCompile(`<script[^>]+src="([^"]*/js/app\.js[^"]*)"`)

	firstBand  = jsVar + `<=` + jsNum + `\?` + jsVar + `\.calc_value=` + jsNum + `:`
	middleBand = jsVar + `>` + jsNum + `&&` + jsVar + `<=` + jsNum + `\?` + jsVar + `\.calc_value=` + jsNum + `\+` + jsNum + `\*\(` + jsVar + `-` + jsNum + `\):`
	lastBand   = jsVar + `>` + jsNum + `&&\(` + jsVar + `\.calc_value=Math\.min\(` + jsNum + `,` + jsNum + `\+` + jsNum + `\*\(` + jsVar + `-` + jsNum + `\)\)\)`
	// The court order is type 2, the writ type 7 on the court's calculator.
	shares = `,2===this\.type&&\(` + jsVar + `\.calc_value=Math\.max\(` + jsNum + `,` + jsNum + `\*` + jsVar + `\.calc_value\)\),7===this\.type&&\(` + jsVar + `\.calc_value=` + jsNum + `\*` + jsVar + `\.calc_value\)`

	scaleRe      = regexp.MustCompile(firstBand + `(?:` + middleBand + `)+` + lastBand + shares)
	firstBandRe  = regexp.MustCompile(`^` + firstBand)
	middleBandRe = regexp.MustCompile(middleBand)
	lastBandRe   = regexp.MustCompile(lastBand + shares)
	// The amount compared and counted over, and the result written to.
	amountVarRe = regexp.MustCompile(`(?:([\w$]+)(?:<=|>)[\d.]|\(([\w$]+)-[\d.])`)
	resultVarRe = regexp.MustCompile(`([\w$]+)\.calc_value`)
	typeRe      = regexp.MustCompile(`\{id:\d+,title:"((?:\\.|[^"\\])*)"(?:,description:"(?:\\.|[^"\\])*")?,sum:` + jsNum + `,sum_u:` + jsNum + `\}`)
)

// CourtScriptURL finds the calculator's script on the calculator page. It
// must be on the court's own host.
func CourtScriptURL(page []byte, pageURL string) (string, error) {
	m := courtScriptRe.FindSubmatch(page)
	if m == nil {
		return "", errors.New("no calculator script on the page")
	}
	base, err := url.Parse(pageURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(string(m[1]))
	if err != nil {
		return "", err
	}
	u := base.ResolveReference(ref)
	if u.Host != base.Host || u.Scheme != "https" {
		return "", errors.New("the calculator script is not on the court's site")
	}
	return u.String(), nil
}

func num(s string) (float64, error) {
	if strings.HasPrefix(s, ".") {
		s = "0" + s
	}
	return strconv.ParseFloat(s, 64)
}

// nums parses every captured number of a match.
func nums(m []string) ([]float64, error) {
	out := make([]float64, 0, len(m)-1)
	for _, s := range m[1:] {
		v, err := num(s)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ParseCourtCalc reads the court's calculator script. Exactly one current
// scale must be there (the old pre-2024 calculator in the same bundle
// starts differently and does not match), it must be consistent, and the
// four fixed sums must be found by their titles.
func ParseCourtCalc(js []byte) (CourtRates, error) {
	src := string(js)
	locs := scaleRe.FindAllStringIndex(src, 2)
	if len(locs) != 1 {
		return CourtRates{}, fmt.Errorf("found %d duty scales on the court's page, want 1", len(locs))
	}
	if err := oneVariableEach(src[locs[0][0]:locs[0][1]]); err != nil {
		return CourtRates{}, err
	}
	scale, err := parseScale(src[locs[0][0]:locs[0][1]])
	if err != nil {
		return CourtRates{}, err
	}
	// The whole bundle: each kind's sum must be there exactly once, so a
	// second list (another component's) is a failed read, not its sums.
	fixed, err := parseFixed(src)
	if err != nil {
		return CourtRates{}, err
	}
	c := CourtRates{Arbitration: scale, Fixed: fixed}
	if err := c.Validate(); err != nil {
		return CourtRates{}, fmt.Errorf("the court's rates do not add up: %w", err)
	}
	return c, nil
}

func parseScale(s string) (DutyScale, error) {
	var sc DutyScale
	f, err := nums(firstBandRe.FindStringSubmatch(s))
	if err != nil || len(f) != 2 {
		return sc, errors.New("first band not read")
	}
	upTo := f[0]
	sc.Bands = append(sc.Bands, DutyBand{UpTo: &upTo, Base: f[1]})
	for _, m := range middleBandRe.FindAllStringSubmatch(s, -1) {
		v, err := nums(m)
		if err != nil {
			return sc, err
		}
		// t>lower && t<=upTo ? base + rate*(t-over)
		lower, up, base, rate, over := v[0], v[1], v[2], v[3], v[4]
		if lower != over {
			return sc, fmt.Errorf("a band from %v counts over %v", lower, over)
		}
		sc.Bands = append(sc.Bands, DutyBand{UpTo: &up, Base: base, Over: over, Rate: rate})
	}
	m := lastBandRe.FindStringSubmatch(s)
	v, err := nums(m)
	if err != nil || len(v) != 8 {
		return sc, errors.New("last band not read")
	}
	// t>lower && calc=min(cap, base+rate*(t-over)), order max(floor, share*calc), writ share*calc
	lower, capSum, base, rate, over := v[0], v[1], v[2], v[3], v[4]
	if lower != over {
		return sc, fmt.Errorf("the last band from %v counts over %v", lower, over)
	}
	sc.Bands = append(sc.Bands, DutyBand{Base: base, Over: over, Rate: rate})
	sc.Cap, sc.OrderFloor, sc.OrderShare, sc.WritShare = capSum, v[5], v[6], v[7]
	return sc, nil
}

// courtKinds pick our fixed kinds by the titles on the court's calculator.
var courtKinds = map[string]func(title string) bool{
	"appeal":      func(t string) bool { return strings.HasPrefix(t, "Апелляционная жалоба") },
	"cassation":   func(t string) bool { return t == "Кассационная жалоба" },
	"supreme":     func(t string) bool { return strings.Contains(t, "Верховный Суд") },
	"nonproperty": func(t string) bool { return strings.Contains(t, "неимущественного характера") },
}

// composeCyrillic: the court writes «й» and «ё» as a letter plus a
// combining mark («и\u0306»); titles are compared composed.
var composeCyrillic = strings.NewReplacer("и\u0306", "й", "И\u0306", "Й", "е\u0308", "ё", "Е\u0308", "Ё")

func parseFixed(list string) (map[string]map[string]float64, error) {
	out := map[string]map[string]float64{}
	for _, m := range typeRe.FindAllStringSubmatch(list, -1) {
		title := composeCyrillic.Replace(m[1])
		for kind, is := range courtKinds {
			if !is(title) {
				continue
			}
			if out[kind] != nil {
				return nil, fmt.Errorf("two entries for %s", kind)
			}
			person, err1 := num(m[2])
			org, err2 := num(m[3])
			if err1 != nil || err2 != nil {
				return nil, fmt.Errorf("bad sum for %s", kind)
			}
			out[kind] = map[string]float64{"person": person, "org": org}
		}
	}
	return out, validateFixed(out)
}

// oneVariableEach checks that every band of the scale compares and counts
// the same amount and writes the same result: the pattern alone cannot
// (Go's regexp has no backreferences).
func oneVariableEach(scale string) error {
	names := func(re *regexp.Regexp) map[string]bool {
		set := map[string]bool{}
		for _, m := range re.FindAllStringSubmatch(scale, -1) {
			for _, g := range m[1:] {
				if g != "" {
					set[g] = true
				}
			}
		}
		return set
	}
	if a, r := names(amountVarRe), names(resultVarRe); len(a) != 1 || len(r) != 1 {
		return fmt.Errorf("the duty scale uses several variables (amount %v, result %v)", keys(a), keys(r))
	}
	return nil
}

func keys(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
