package tmpl

import (
	"strings"
	"testing"
)

func aiBlocks() []Block {
	return []Block{
		{ID: "b1", Style: "title", Text: "ДОГОВОР ХРАНЕНИЯ"},
		{ID: "b2", Style: "heading", Text: "ПРЕДМЕТ ДОГОВОРА"},
		{ID: "b3", Style: "clause", Text: "Хранитель обязуется хранить вещь."},
		{ID: "b4", Style: "cols", Cols: []string{"Поклажедатель", "Хранитель"}},
	}
}

func TestValidateAIBlocks(t *testing.T) {
	if err := ValidateAIBlocks(aiBlocks()); err != nil {
		t.Fatalf("valid: %v", err)
	}
	cases := map[string]func(b []Block) []Block{
		"too few":       func(b []Block) []Block { return b[:2] },
		"bad style":     func(b []Block) []Block { b[2].Style = "right"; return b },
		"placeholder":   func(b []Block) []Block { b[2].Text = "Цена {{price}}"; return b },
		"one column":    func(b []Block) []Block { b[3].Cols = []string{"Один"}; return b },
		"long text":     func(b []Block) []Block { b[2].Text = strings.Repeat("я", 2001); return b },
		"empty text":    func(b []Block) []Block { b[2].Text = "  "; return b },
		"duplicate ids": func(b []Block) []Block { b[2].ID = "b2"; return b },
	}
	for name, mutate := range cases {
		if err := ValidateAIBlocks(mutate(aiBlocks())); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	many := make([]Block, 81)
	for i := range many {
		many[i] = Block{ID: "x" + strings.Repeat("i", i+1), Style: "para", Text: "т"}
	}
	if err := ValidateAIBlocks(many); err == nil {
		t.Error("81 blocks: want error")
	}
}

func TestFromBlocksRenders(t *testing.T) {
	tp := FromBlocks("Договор хранения", aiBlocks())
	if tp.Slug != "" || tp.Title != "Договор хранения" || len(tp.Steps) != 0 {
		t.Fatalf("template: %+v", tp)
	}
	doc := Render(tp, Data{}, Edits{})
	text := doc.Text()
	for _, want := range []string{"1. ПРЕДМЕТ ДОГОВОРА", "1.1. Хранитель обязуется хранить вещь."} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered text lacks %q:\n%s", want, text)
		}
	}
}

func TestFromBlocksKeepsBracesAsText(t *testing.T) {
	tp := FromBlocks("Д", []Block{{ID: "b1", Style: "para", Text: "Сумма {{price}} и {{#if x}}условие{{/if}}"}})
	if got := Render(tp, Data{}, Edits{}).Text(); !strings.Contains(got, "{{price}}") || !strings.Contains(got, "{{#if x}}условие{{/if}}") {
		t.Fatalf("raw text changed: %q", got)
	}
}
