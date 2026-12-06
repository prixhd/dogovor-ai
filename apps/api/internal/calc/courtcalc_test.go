package calc

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

func courtScript(t *testing.T, name string) string {
	t.Helper()
	raw, err := os.ReadFile("testdata/" + name)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func defaultCourtRates() CourtRates {
	d := DefaultDutyRates()
	return CourtRates{Arbitration: d.Arbitration, Fixed: d.Fixed}
}

// testdata/court-calc.js is the duty calculator of msk.arbitr.ru's
// /js/app.js as of 06.12.2026: it carries exactly our seed rates.
func TestParseCourtCalcReadsTheCourtScript(t *testing.T) {
	got, err := ParseCourtCalc([]byte(courtScript(t, "court-calc.js")))
	if err != nil {
		t.Fatal(err)
	}
	if want := defaultCourtRates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got  %+v\nwant %+v", got, want)
	}
}

// A rebuild renames the minified variables; the numbers still count.
func TestParseCourtCalcSurvivesRenamedVariables(t *testing.T) {
	js := courtScript(t, "court-calc.js")
	js = strings.NewReplacer("e.calc_value", "q.calc_value", "(t-", "(z-", "t<=", "z<=", "t>", "z>").Replace(js)
	got, err := ParseCourtCalc([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, defaultCourtRates()) {
		t.Fatalf("got %+v", got)
	}
}

// A consistent change on the court's side is read as it is.
func TestParseCourtCalcReadsAChange(t *testing.T) {
	js := strings.NewReplacer(
		"1e4+.05*(t-1e5)", "1e4+.06*(t-1e5)",
		"55e3+.03*(t-1e6)", "64e3+.03*(t-1e6)",
		"325e3+.01*(t-1e7)", "334e3+.01*(t-1e7)",
		"725e3+.005*(t-5e7)", "734e3+.005*(t-5e7)",
		"Math.max(8e3,.5*e.calc_value)", "Math.max(9e3,.5*e.calc_value)",
		`"Кассационная жалоба",sum:2e4,sum_u:5e4`, `"Кассационная жалоба",sum:25e3,sum_u:6e4`,
	).Replace(courtScript(t, "court-calc.js"))
	got, err := ParseCourtCalc([]byte(js))
	if err != nil {
		t.Fatal(err)
	}
	if got.Arbitration.Bands[1].Rate != 0.06 || got.Arbitration.Bands[4].Base != 734_000 || got.Arbitration.OrderFloor != 9_000 {
		t.Fatalf("scale: %+v", got.Arbitration)
	}
	if got.Fixed["cassation"]["person"] != 25_000 || got.Fixed["cassation"]["org"] != 60_000 || got.Fixed["appeal"]["org"] != 30_000 {
		t.Fatalf("fixed: %+v", got.Fixed)
	}
}

// The bundle also keeps the court's old calculator (the scale before
// 2024, which starts «Math.max(2e3,.04*r)»): it is never taken for the
// current one.
func TestParseCourtCalcIgnoresTheOldCalculator(t *testing.T) {
	old := courtScript(t, "court-calc-old.js")
	got, err := ParseCourtCalc([]byte(old + ";" + courtScript(t, "court-calc.js")))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, defaultCourtRates()) {
		t.Fatalf("got %+v", got)
	}
	if _, err := ParseCourtCalc([]byte(old)); err == nil {
		t.Fatal("the old calculator alone: no error")
	}
}

// Anything that does not read as one consistent scale is a failed read,
// not new rates.
func TestParseCourtCalcRejectsWhatItCannotTrust(t *testing.T) {
	js := courtScript(t, "court-calc.js")
	for name, page := range map[string]string{
		"an empty page":                 "",
		"a jump between bands":          strings.Replace(js, "55e3+.03*(t-1e6)", "60e3+.03*(t-1e6)", 1),
		"a band that skips a range":     strings.Replace(js, "t>1e6&&t<=1e7", "t>2e6&&t<=1e7", 1),
		"no court order share":          strings.Replace(js, "Math.max(8e3,.5*e.calc_value)", "e.calc_value", 1),
		"no cassation sum":              strings.Replace(js, `"Кассационная жалоба",sum:2e4`, `"Жалоба",sum:2e4`, 1),
		"two current calculators":       js + ";" + js,
		"a fixed sum that is not a sum": strings.Replace(js, `"Кассационная жалоба",sum:2e4`, `"Кассационная жалоба",sum:0`, 1),
	} {
		if got, err := ParseCourtCalc([]byte(page)); err == nil {
			t.Errorf("%s: read %+v", name, got)
		}
	}
}

func TestCourtScriptURL(t *testing.T) {
	page := `<script src="/assets/js/jquery-3.6.0.min.js?v=1"></script><script src="/js/app.js?v=19112026121057"></script>`
	got, err := CourtScriptURL([]byte(page), "https://msk.arbitr.ru/process/duty/calc")
	if err != nil || got != "https://msk.arbitr.ru/js/app.js?v=19112026121057" {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := CourtScriptURL([]byte(`<script src="https://evil.example/js/app.js"></script>`), "https://msk.arbitr.ru/process/duty/calc"); err == nil {
		t.Fatal("a script on another host: no error")
	}
	if _, err := CourtScriptURL([]byte(`<p>Нет калькулятора</p>`), "https://msk.arbitr.ru/process/duty/calc"); err == nil {
		t.Fatal("no script: no error")
	}
}

// Another component's list of sums (an old calculator, or one moved after
// a rebuild) anywhere in the bundle makes the fixed sums ambiguous: a
// failed read, never the other list's sums.
func TestParseCourtCalcRefusesASecondListOfSums(t *testing.T) {
	js := courtScript(t, "court-calc.js")
	other := `data:function(){return{types:[{id:3,title:"Кассационная жалоба",sum:4e3,sum_u:1e4}]}},`
	at := strings.Index(js, "t<=1e5?")
	if _, err := ParseCourtCalc([]byte(js[:at] + other + js[at:])); err == nil {
		t.Fatal("a second cassation sum between the list and the scale: no error")
	}
}

// The court order and writ shares are the ones of types 2 and 7.
func TestParseCourtCalcSharesBelongToTheirTypes(t *testing.T) {
	js := strings.Replace(courtScript(t, "court-calc.js"), "2===this.type&&(e.calc_value=Math.max(8e3", "9===this.type&&(e.calc_value=Math.max(8e3", 1)
	if _, err := ParseCourtCalc([]byte(js)); err == nil {
		t.Fatal("the order share of another type: no error")
	}
}

// Every band must count the same amount into the same result: a band over
// another variable is code we do not understand, so a failed read.
func TestParseCourtCalcRefusesMixedVariables(t *testing.T) {
	base := courtScript(t, "court-calc.js")
	for name, swap := range map[string][2]string{
		"amount":  {"t>1e5&&t<=1e6?e.calc_value=1e4+.05*(t-1e5):", "t>1e5&&t<=1e6?e.calc_value=1e4+.05*(n-1e5):"},
		"compare": {"t>1e5&&t<=1e6?", "n>1e5&&t<=1e6?"},
		"result":  {"t>1e5&&t<=1e6?e.calc_value=", "t>1e5&&t<=1e6?r.calc_value="},
	} {
		js := strings.Replace(base, swap[0], swap[1], 1)
		if js == base {
			t.Fatalf("%s: the fixture has no %q", name, swap[0])
		}
		if _, err := ParseCourtCalc([]byte(js)); err == nil {
			t.Errorf("%s: read a scale over two variables", name)
		}
	}
}
