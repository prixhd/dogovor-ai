package tmpl

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "update golden files")

// templatesDir points at the repository templates directory.
func templatesDir() string {
	if d := os.Getenv("TEMPLATES_DIR"); d != "" {
		return d
	}
	return filepath.Join("..", "..", "..", "..", "templates")
}

func TestRenderInlineAndConditions(t *testing.T) {
	tp := validTemplate()
	doc := Render(tp, Data{"a.name": "ООО <Ромашка>", "flag": true, "months": 3}, Edits{})
	if got := doc.Blocks[0].Plain(); got != "Hi ООО <Ромашка>" {
		t.Fatalf("block 0: %q", got)
	}
	if len(doc.Blocks) != 2 || doc.Blocks[1].Plain() != "1. 3" {
		t.Fatalf("conditional clause: %+v", doc.Blocks)
	}
	doc = Render(tp, Data{"flag": false}, Edits{})
	if len(doc.Blocks) != 1 {
		t.Fatal("hidden block rendered")
	}
	if !doc.Blocks[0].Segments[1].Missing {
		t.Fatal("empty field should be marked missing")
	}
}

func TestRenderNoDoubleDot(t *testing.T) {
	tp := validTemplate()
	tp.Steps[0].Fields = append(tp.Steps[0].Fields, Field{ID: "d", Label: "D", Type: TypeDate})
	tp.Body[0].Text = "С {{d}}."
	if got := Render(tp, Data{"d": "2026-12-01"}, Edits{}).Blocks[0].Plain(); got != "С «01» декабря 2026 г." {
		t.Fatalf("got %q", got)
	}
}

func TestRenderEdits(t *testing.T) {
	tp := validTemplate()
	edits := Edits{
		Replaced: map[string]string{"b1": "Новый заголовок"},
		Inserted: []InsertedBlock{{ID: "ai-1", After: "b1", Style: "clause", Text: "Вставленный пункт"}},
	}
	doc := Render(tp, Data{"flag": true, "months": 2}, edits)
	var lines []string
	for _, b := range doc.Blocks {
		lines = append(lines, b.Plain())
	}
	want := "Новый заголовок|1. Вставленный пункт|2. 2"
	if got := strings.Join(lines, "|"); got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	doc = Render(tp, Data{"flag": true}, Edits{Deleted: []string{"b2"}})
	if len(doc.Blocks) != 1 {
		t.Fatal("deleted block rendered")
	}
}

// TestGolden renders every template with its fixture and compares with the
// golden text file. Run `go test ./internal/tmpl -update` to refresh.
func TestGolden(t *testing.T) {
	dir := templatesDir()
	reg, err := LoadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(reg.List()) == 0 {
		t.Fatal("no templates loaded")
	}
	for _, tp := range reg.List() {
		t.Run(tp.Slug, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join(dir, "testdata", tp.Slug+".json"))
			if err != nil {
				t.Fatalf("fixture: %v", err)
			}
			var data Data
			if err := json.Unmarshal(raw, &data); err != nil {
				t.Fatal(err)
			}
			if errs := ValidateData(tp, data); len(errs) > 0 {
				t.Fatalf("fixture invalid: %v", errs)
			}
			got := Render(tp, data, Edits{}).Text()
			golden := filepath.Join(dir, "testdata", tp.Slug+".golden.txt")
			if *update {
				if err := os.WriteFile(golden, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(golden)
			if err != nil {
				t.Fatalf("golden: %v (run with -update)", err)
			}
			if got != string(want) {
				t.Fatalf("render differs from golden %s\n--- got ---\n%s", golden, got)
			}
			if strings.Contains(got, "{{") {
				t.Fatal("unrendered placeholder")
			}
		})
	}
}

func TestHintRendered(t *testing.T) {
	tp := validTemplate()
	tp.Body[1].Hint = "Пояснение к сроку"
	doc := Render(tp, Data{"flag": true, "months": 2}, Edits{
		Inserted: []InsertedBlock{{ID: "ai-1", After: "b2", Style: "clause", Text: "Новый"}},
	})
	if doc.Blocks[1].Hint != "Пояснение к сроку" || doc.Blocks[2].Hint != "" {
		t.Fatalf("hints: %+v", doc.Blocks)
	}
	if strings.Contains(doc.Text(), "Пояснение") {
		t.Fatal("hint leaked into plain text")
	}
	doc = Render(tp, Data{"flag": true}, Edits{Replaced: map[string]string{"b2": "Заменён"}})
	if doc.Blocks[1].Hint != "Пояснение к сроку" {
		t.Fatal("replaced block must keep its hint")
	}
}

// A value left in a field that its condition now hides must not reach the
// document: the user switched the option off. Example: a claim with the
// contract penalty must not also demand art. 395 interest (art. 395 p.4).
func TestRenderIgnoresHiddenFields(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	tp, ok := reg.Get("pretenziya")
	if !ok {
		t.Fatal("pretenziya not loaded")
	}
	raw, _ := os.ReadFile(filepath.Join(templatesDir(), "testdata", "pretenziya.json"))
	var d Data
	if err := json.Unmarshal(raw, &d); err != nil {
		t.Fatal(err)
	}
	d["interest"] = true // chosen first…
	d["penalty"] = true  // …then the penalty, which hides the interest option
	d["penalty_rate"] = "0,1"
	text := Render(tp, d, Edits{}).Text()
	if strings.Contains(text, "395") {
		t.Fatalf("hidden interest option still rendered:\n%s", text)
	}
	if !strings.Contains(text, "неустойк") {
		t.Fatal("the penalty should be there")
	}
}

// Visibility can chain: a field hidden by a hidden field is hidden too.
func TestVisibleDataChains(t *testing.T) {
	tp := &Template{Steps: []Step{{ID: "s", Fields: []Field{
		{ID: "a", Type: TypeToggle},
		{ID: "b", Type: TypeToggle, ShowIf: "a"},
		{ID: "c", Type: TypeText, ShowIf: "b"},
	}}}}
	got := visibleData(tp, Data{"a": false, "b": true, "c": "x"})
	if _, ok := got["b"]; ok {
		t.Fatal("b is hidden by a")
	}
	if _, ok := got["c"]; ok {
		t.Fatal("c is hidden by b, which is hidden")
	}
}

// Website documents (client's edits, п. 4): drafts in their own category that
// render without signatures and without broken text when the form is empty.
func TestSiteTemplates(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, slug := range []string{"oferta-uslugi", "polzovatelskoe-soglashenie", "politika-pd", "soglasie-pd"} {
		tp, ok := reg.Get(slug)
		if !ok {
			t.Errorf("template %s is missing", slug)
			continue
		}
		if tp.Category != "sites" || tp.Status != "reviewed" {
			t.Errorf("%s: category %q status %q, want sites/reviewed", slug, tp.Category, tp.Status)
		}
		if len(tp.Roles) != 1 || tp.Roles[0].ID != "owner" {
			t.Errorf("%s: want the single role owner, got %+v", slug, tp.Roles)
		}
		got := Render(tp, Data{}, Edits{}).Text()
		if strings.Contains(got, "{{") {
			t.Errorf("%s: unrendered placeholder in an empty form", slug)
		}
		if strings.Contains(got, "_____________ /") {
			t.Errorf("%s: a website document has no signature lines", slug)
		}
	}
}

// A person's address must not reach the AI: any address bound to a role that
// may be a person is sensitive (review of 05.12: the offer's owner).
func TestPersonAddressesAreSensitive(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range reg.List() {
		person := map[string]bool{}
		for _, r := range tp.Roles {
			for _, k := range r.Kinds {
				person[r.ID] = person[r.ID] || k == "person"
			}
		}
		for _, s := range tp.Steps {
			for _, f := range s.Fields {
				if f.Bind == "address" && person[f.Role] && !f.Sensitive {
					t.Errorf("%s: %s is a person's address but not sensitive", tp.Slug, f.ID)
				}
			}
		}
	}
}

// The offer must not let a seller of access keep the whole payment: the
// «considered rendered on silence» clause is only for work by request, and
// access is refunded for the unused period (review of 05.12, ст. 782 ГК РФ).
func TestOfferRefundIsFairForAccess(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	tp, _ := reg.Get("oferta-uslugi")
	text := func(d Data) string { return Render(tp, d, Edits{}).Text() }
	access := text(Data{"format": "access", "access_days": float64(90)})
	if strings.Contains(access, "считаются оказанными, если") {
		t.Error("access format: silence must not make the whole course «rendered»")
	}
	if !strings.Contains(access, "пропорционально") {
		t.Error("access format: refund for the unused access period is missing")
	}
	if !strings.Contains(text(Data{"format": "work"}), "считаются оказанными, если") {
		t.Error("work format keeps the acceptance-on-silence clause")
	}
	if _, bad := ValidateData(tp, Data{"start_days": float64(0)})["start_days"]; !bad {
		t.Error("start_days 0 is accepted and would render «не позднее 0 рабочих дней»")
	}
	for _, b := range tp.Body {
		if strings.Contains(b.Hint, "«не оферта»") {
			t.Errorf("%s: hint misstates ст. 437 ГК РФ about «не оферта»", b.ID)
		}
	}
}

// The policy and the consent describe the same processing: both ask the same
// questions about the data and its purposes, so filled from one card with the
// same answers they never disagree (site documents, step 2).
func TestPolicyAndConsentAskTheSameData(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	toggles := func(slug string) map[string]string {
		tp, ok := reg.Get(slug)
		if !ok {
			t.Fatalf("template %s is missing", slug)
		}
		out := map[string]string{}
		for _, s := range tp.Steps {
			if s.ID != "data" {
				continue
			}
			for _, f := range s.Fields {
				out[f.ID] = f.Label
			}
		}
		return out
	}
	p, c := toggles("politika-pd"), toggles("soglasie-pd")
	if len(p) < 5 {
		t.Fatalf("policy asks too little about the data: %v", p)
	}
	for id, label := range p {
		if c[id] != label {
			t.Errorf("consent field %s = %q, policy has %q", id, c[id], label)
		}
	}
	if len(c) != len(p) {
		t.Errorf("consent data fields %v differ from the policy's %v", c, p)
	}
}

// The consent is a separate document with everything ст. 9 ч. 4 152-ФЗ lists
// that applies to a website: operator, purposes, data, actions, term and how
// to withdraw it.
func TestConsentNamesWhatTheLawRequires(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	tp, _ := reg.Get("soglasie-pd")
	got := Render(tp, Data{"owner.name": "ИП Петрова Анна Сергеевна", "owner.address": "г. Москва, ул. Тверская, д. 1", "owner.email": "hello@example.ru", "site": "example.ru", "d_name": true, "d_email": true, "processors": "ООО «Платёж», г. Москва"}, Edits{}).Text()
	for _, want := range []string{"ИП Петрова Анна Сергеевна", "адрес: г. Москва, ул. Тверская, д. 1", "Связаться со мной", "имя", "адрес электронной почты", "Сбор, запись", "отозвать", "hello@example.ru", "example.ru", "ООО «Платёж», г. Москва"} {
		if !strings.Contains(got, want) {
			t.Errorf("consent lacks %q", want)
		}
	}
	if strings.Contains(got, "телефон") {
		t.Error("consent lists the phone though the site does not collect it")
	}
}

// The operator's address is part of the consent (ст. 9 ч. 4 152-ФЗ), so the
// form requires it rather than dropping it silently (review of 05.12).
func TestConsentRequiresOperatorAddress(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	tp, _ := reg.Get("soglasie-pd")
	errs := ValidateData(tp, Data{"site": "example.ru", "date": "2026-12-05", "owner.name": "ИП Петрова", "owner.inn": "500100732259", "owner.email": "a@example.ru"})
	if _, ok := errs["owner.address"]; !ok {
		t.Errorf("consent without the operator's address must not validate, got %v", errs)
	}
}

// Cookies and analytics are set on page load, before any form is sent: the
// consent given by a form checkbox must not claim to cover them, and the
// policy must not say it only processes what users type in (review of 05.12).
func TestCookiesAreNotCoveredByTheFormConsent(t *testing.T) {
	reg, err := LoadDir(templatesDir())
	if err != nil {
		t.Fatal(err)
	}
	d := Data{"site": "example.ru", "owner.name": "ИП Петрова", "owner.email": "a@example.ru", "d_name": true, "d_cookies": true}
	c, _ := reg.Get("soglasie-pd")
	consent := Render(c, d, Edits{}).Text()
	if strings.Contains(consent, "IP-адрес") || strings.Contains(consent, "анализировать") {
		t.Error("the form consent lists cookie and analytics data")
	}
	if !strings.Contains(consent, "cookie") {
		t.Error("the consent should say cookies are asked for separately")
	}
	p, _ := reg.Get("politika-pd")
	policy := Render(p, d, Edits{}).Text()
	if strings.Contains(policy, "только те данные, которые пользователь сам указывает") {
		t.Error("the policy says it processes only typed-in data while it lists cookies")
	}
}

// The word "day" agrees with the number before it. After "в течение",
// "не позднее" and the like it is genitive ("в течение 1 рабочего дня",
// "не позднее 3 рабочих дней"); elsewhere it is the counting form
// ("на 1 день", "через 2 рабочих дня", "продолжительностью 5 дней").
func TestDaysAgreeWithNumber(t *testing.T) {
	tp := validTemplate()
	tp.Body[1].Text = "через {{months}} рабочих дней, в течение {{months}} календарных дней, не позднее {{months}} дней, на {{months}} дней; срок {{months}} днейка"
	cases := map[any]string{
		1:     "1. через 1 рабочий день, в течение 1 календарного дня, не позднее 1 дня, на 1 день; срок 1 днейка",
		2:     "1. через 2 рабочих дня, в течение 2 календарных дней, не позднее 2 дней, на 2 дня; срок 2 днейка",
		5:     "1. через 5 рабочих дней, в течение 5 календарных дней, не позднее 5 дней, на 5 дней; срок 5 днейка",
		11:    "1. через 11 рабочих дней, в течение 11 календарных дней, не позднее 11 дней, на 11 дней; срок 11 днейка",
		12:    "1. через 12 рабочих дней, в течение 12 календарных дней, не позднее 12 дней, на 12 дней; срок 12 днейка",
		21:    "1. через 21 рабочий день, в течение 21 календарного дня, не позднее 21 дня, на 21 день; срок 21 днейка",
		22:    "1. через 22 рабочих дня, в течение 22 календарных дней, не позднее 22 дней, на 22 дня; срок 22 днейка",
		101:   "1. через 101 рабочий день, в течение 101 календарного дня, не позднее 101 дня, на 101 день; срок 101 днейка",
		111:   "1. через 111 рабочих дней, в течение 111 календарных дней, не позднее 111 дней, на 111 дней; срок 111 днейка",
		"3":   "1. через 3 рабочих дня, в течение 3 календарных дней, не позднее 3 дней, на 3 дня; срок 3 днейка",
		"2,5": "1. через 2,5 рабочих дней, в течение 2,5 календарных дней, не позднее 2,5 дней, на 2,5 дней; срок 2,5 днейка",
	}
	for n, want := range cases {
		if got := Render(tp, Data{"flag": true, "months": n}, Edits{}).Blocks[1].Plain(); got != want {
			t.Errorf("%v: %q", n, got)
		}
	}
	// A blank field keeps the plural: "____ рабочих дней".
	doc := Render(tp, Data{"flag": true}, Edits{})
	if got := doc.Blocks[1].Plain(); !strings.Contains(got, " рабочих дней,") {
		t.Errorf("blank: %q", got)
	}
}

// Hours agree too ("40 часов", "21 час", "24 часа"), and more words take the
// genitive ("по истечении 1 дня", "после 21 дня").
func TestHoursAndMoreGenitiveWords(t *testing.T) {
	tp := validTemplate()
	tp.Body[1].Text = "{{months}} часов в неделю; по истечении {{months}} дней, после {{months}} дней, в пределах {{months}} дней, на протяжении {{months}} дней"
	cases := map[any]string{
		1:  "1. 1 час в неделю; по истечении 1 дня, после 1 дня, в пределах 1 дня, на протяжении 1 дня",
		21: "1. 21 час в неделю; по истечении 21 дня, после 21 дня, в пределах 21 дня, на протяжении 21 дня",
		24: "1. 24 часа в неделю; по истечении 24 дней, после 24 дней, в пределах 24 дней, на протяжении 24 дней",
		40: "1. 40 часов в неделю; по истечении 40 дней, после 40 дней, в пределах 40 дней, на протяжении 40 дней",
	}
	for n, want := range cases {
		if got := Render(tp, Data{"flag": true, "months": n}, Edits{}).Blocks[1].Plain(); got != want {
			t.Errorf("%v: %q", n, got)
		}
	}
}
