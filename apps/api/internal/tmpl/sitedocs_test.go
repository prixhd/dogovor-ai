package tmpl

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// renderSiteDoc renders a repository template with its fixture, changed by
// set (nil removes a value).
func renderSiteDoc(t *testing.T, slug string, set map[string]any) string {
	t.Helper()
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	tp, ok := reg.Get(slug)
	if !ok {
		t.Fatalf("no template %s", slug)
	}
	raw, err := os.ReadFile(filepath.Join(templatesDir(), "testdata", slug+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	for k, v := range set {
		if v == nil {
			delete(d, k)
		} else {
			d[k] = v
		}
	}
	return Render(tp, d, Edits{}).Text()
}

var allPolicyData = map[string]any{"d_name": false, "d_email": false, "d_phone": false, "d_address": false, "d_cookies": false}

func with(base map[string]any, more map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range base {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// The data list ends with a full stop whatever is switched on; with nothing
// switched on there is no list and no dangling colon.
func TestPolicyDataListPunctuation(t *testing.T) {
	one := renderSiteDoc(t, "politika-pd", with(allPolicyData, map[string]any{"d_phone": true}))
	if !strings.Contains(one, "номер телефона.") || strings.Contains(one, "номер телефона;") {
		t.Errorf("one item:\n%s", one)
	}
	two := renderSiteDoc(t, "politika-pd", with(allPolicyData, map[string]any{"d_name": true, "d_address": true}))
	if !strings.Contains(two, "имя;") || !strings.Contains(two, "адрес доставки.") {
		t.Errorf("two items:\n%s", two)
	}
	none := renderSiteDoc(t, "politika-pd", allPolicyData)
	if strings.Contains(none, "для целей ниже:") || !strings.Contains(none, "Сайт не собирает персональные данные через формы") {
		t.Errorf("no data:\n%s", none)
	}
	full := renderSiteDoc(t, "politika-pd", nil)
	if strings.Count(full, "по поручению Оператора") != 1 {
		t.Errorf("repeated phrase:\n%s", full)
	}
}

func TestConsentDataList(t *testing.T) {
	two := renderSiteDoc(t, "soglasie-pd", with(allPolicyData, map[string]any{"d_name": true, "d_email": true}))
	if !strings.Contains(two, "имя;") || !strings.Contains(two, "адрес электронной почты.") {
		t.Errorf("two items:\n%s", two)
	}
	none := renderSiteDoc(t, "soglasie-pd", with(allPolicyData, map[string]any{"d_cookies": true}))
	if !strings.Contains(none, "данные, которые я сам укажу в форме на Сайте.") {
		t.Errorf("no data:\n%s", none)
	}
}

// A blank policy or offer address reads the same way: "размещённой на Сайте".
func TestAgreementBlankAddresses(t *testing.T) {
	got := renderSiteDoc(t, "polzovatelskoe-soglashenie", map[string]any{"policy_url": nil, "offer_url": nil})
	if !strings.Contains(got, "политикой обработки персональных данных, размещённой на Сайте.") || !strings.Contains(got, "на условиях оферты, размещённой на Сайте.") || strings.Contains(got, blank) {
		t.Errorf("blank addresses:\n%s", got)
	}
	filled := renderSiteDoc(t, "polzovatelskoe-soglashenie", nil)
	if !strings.Contains(filled, "размещённой по адресу risuem-vmeste.ru/privacy") || !strings.Contains(filled, "размещённой по адресу risuem-vmeste.ru/oferta") {
		t.Errorf("filled addresses:\n%s", filled)
	}
}
