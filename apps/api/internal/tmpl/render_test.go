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
	for _, slug := range []string{"oferta-uslugi", "polzovatelskoe-soglashenie"} {
		tp, ok := reg.Get(slug)
		if !ok {
			t.Errorf("template %s is missing", slug)
			continue
		}
		if tp.Category != "sites" || tp.Status != "draft" {
			t.Errorf("%s: category %q status %q, want sites/draft", slug, tp.Category, tp.Status)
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
