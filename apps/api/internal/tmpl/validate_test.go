package tmpl

import (
	"strings"
	"testing"
)

func validTemplate() *Template {
	return &Template{
		Slug: "t", Version: 1, Title: "T", Category: "labor", Status: "draft", Minutes: 5,
		Roles: []Role{{ID: "a", Label: "A", Kinds: []string{"org"}}},
		Steps: []Step{{ID: "s", Title: "S", Fields: []Field{
			{ID: "a.name", Label: "Name", Type: TypeText, Role: "a", Bind: "name", Required: true},
			{ID: "flag", Label: "Flag", Type: TypeToggle},
			{ID: "months", Label: "Months", Type: TypeNumber, ShowIf: "flag"},
			{ID: "mode", Label: "Mode", Type: TypeSelect, Options: []Option{{Value: "x", Label: "X"}}},
		}}},
		Body: []Block{{ID: "b1", Style: "title", Text: "Hi {{a.name}}"}, {ID: "b2", Style: "clause", Text: "{{months}}", If: "flag"}},
	}
}

func TestValidateOK(t *testing.T) {
	if err := Validate(validTemplate()); err != nil {
		t.Fatal(err)
	}
}

func TestValidateErrors(t *testing.T) {
	cases := map[string]func(*Template){
		"unknown field type":         func(t *Template) { t.Steps[0].Fields[1].Type = "blob" },
		"duplicate field id":         func(t *Template) { t.Steps[0].Fields[1].ID = "a.name" },
		"unknown field in body":      func(t *Template) { t.Body[0].Text = "{{nope}}" },
		"unknown field in condition": func(t *Template) { t.Body[1].If = "ghost" },
		"unknown role":               func(t *Template) { t.Steps[0].Fields[0].Role = "zzz" },
		"select without options":     func(t *Template) { t.Steps[0].Fields[3].Options = nil },
		"invalid status":             func(t *Template) { t.Status = "approved" },
		"reviewed without date":      func(t *Template) { t.Status = "reviewed" },
		"duplicate block id":         func(t *Template) { t.Body[1].ID = "b1" },
		"unknown block style":        func(t *Template) { t.Body[1].Style = "fancy" },
		"unknown filter":             func(t *Template) { t.Body[0].Text = "{{a.name|shout}}" },
		"missing slug":               func(t *Template) { t.Slug = "" },
	}
	for name, mutate := range cases {
		tp := validTemplate()
		mutate(tp)
		if err := Validate(tp); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
}

func TestValidateDataRequiredAndHidden(t *testing.T) {
	tp := validTemplate()
	errs := ValidateData(tp, Data{"flag": false, "months": "abc"})
	if _, ok := errs["a.name"]; !ok {
		t.Error("required field must be reported")
	}
	if _, ok := errs["months"]; ok {
		t.Error("hidden field must not be validated")
	}
	errs = ValidateData(tp, Data{"a.name": "X", "flag": true, "months": "abc"})
	if !strings.Contains(errs["months"], "число") {
		t.Errorf("number validation: %v", errs)
	}
}

func TestValidateHint(t *testing.T) {
	tp := validTemplate()
	tp.Body[1].Hint = strings.Repeat("я", 501)
	if err := Validate(tp); err == nil || !strings.Contains(err.Error(), "пояснение к пункту b2 длиннее 500 символов") {
		t.Fatalf("long hint: %v", err)
	}
	tp.Body[1].Hint = "см. {{months}}"
	if err := Validate(tp); err == nil || !strings.Contains(err.Error(), "в пояснении к пункту b2 нельзя использовать {{…}}") {
		t.Fatalf("placeholder in hint: %v", err)
	}
	tp.Body[1].Hint = "  \n "
	if err := Validate(tp); err == nil || !strings.Contains(err.Error(), "пояснение к пункту b2 пустое") {
		t.Fatalf("blank hint: %v", err)
	}
	tp.Body[1].Hint = HintPlaceholder
	if err := Validate(tp); err == nil || !strings.Contains(err.Error(), "замените заготовку пояснения к пункту b2") {
		t.Fatalf("placeholder hint: %v", err)
	}
	tp.Body[1].Hint = "Обычное пояснение"
	if err := Validate(tp); err != nil {
		t.Fatal(err)
	}
	tp.Body[0].Hint = "Не будет видно"
	tp.Body[0].Style = "title"
	if err := Validate(tp); err == nil || !strings.Contains(err.Error(), "у пункта b1 со стилем title пояснение не показывается") {
		t.Fatalf("hint on title: %v", err)
	}
}

// An empty required field does not block a document: it is reported as
// missing and left as a blank line; a wrong value is still an error.
func TestMissingRequiredIsNotAnError(t *testing.T) {
	tp := validTemplate()
	if errs := ValidateFormat(tp, Data{}); len(errs) != 0 {
		t.Fatalf("empty required field must not be a format error: %v", errs)
	}
	if got := MissingRequired(tp, Data{}); len(got) != 1 || got[0] != "a.name" {
		t.Fatalf("missing = %v, want [a.name]", got)
	}
	if got := MissingRequired(tp, Data{"a.name": "ООО «Ромашка»"}); len(got) != 0 {
		t.Fatalf("filled field reported missing: %v", got)
	}
	if errs := ValidateFormat(tp, Data{"flag": true, "months": "много"}); errs["months"] == "" {
		t.Fatal("a non-number in a number field must stay an error")
	}
	// The combined check used by the admin preview still reports both.
	if errs := ValidateData(tp, Data{}); errs["a.name"] == "" {
		t.Fatal("ValidateData must still report the missing required field")
	}
}

// "{{#if a}}x{{else}}y{{/if}}" is rendered, so it validates; a stray
// "{{else}}" outside a condition does not.
func TestValidateInlineElse(t *testing.T) {
	tp := validTemplate()
	tp.Body[1].Text = "{{months}}{{#if flag}};{{else}}.{{/if}}"
	if err := Validate(tp); err != nil {
		t.Fatalf("inline else: %v", err)
	}
	tp.Body[1].Text = "{{months}}{{else}}"
	if err := Validate(tp); err == nil {
		t.Fatal("stray else accepted")
	}
}
