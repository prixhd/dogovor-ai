package ai

import (
	"context"
	"strings"
	"testing"
)

func TestParseDraft(t *testing.T) {
	raw := "Вот документ:\n```json\n" + `{"title":"Договор хранения","blocks":[
		{"style":"title","text":"ДОГОВОР ХРАНЕНИЯ"},
		{"style":"heading","text":"ПРЕДМЕТ"},
		{"style":"clause","text":"  Хранитель хранит вещь.  "},
		{"style":"cols","cols":["Поклажедатель","Хранитель"]}]}` + "\n```"
	title, blocks, err := ParseDraft(raw)
	if err != nil || title != "Договор хранения" || len(blocks) != 4 {
		t.Fatalf("parse: %v %q %d", err, title, len(blocks))
	}
	if blocks[0].ID != "b1" || blocks[3].ID != "b4" || blocks[2].Text != "Хранитель хранит вещь." || len(blocks[3].Cols) != 2 {
		t.Fatalf("blocks: %+v", blocks)
	}
	for name, bad := range map[string]string{
		"not json":  "Не могу составить документ",
		"no blocks": `{"title":"Т","blocks":[]}`,
		"bad style": `{"title":"Т","blocks":[{"style":"title","text":"Т"},{"style":"table","text":"x"},{"style":"para","text":"п"}]}`,
	} {
		if _, _, err := ParseDraft(bad); err == nil {
			t.Errorf("%s: want error", name)
		}
	}
	// Placeholder braces from the model (or echoed from the description) are
	// neutralised instead of failing the whole draft.
	if _, blocks, err := ParseDraft(`{"title":"Т","blocks":[{"style":"title","text":"Т"},{"style":"clause","text":"Цена {{x}}"},{"style":"para","text":"п"}]}`); err != nil || strings.Contains(blocks[1].Text, "{{") {
		t.Fatalf("braces: %v %+v", err, blocks)
	}
	// A missing title falls back to the first title block.
	if title, _, err := ParseDraft(`{"blocks":[{"style":"title","text":"ДОВЕРЕННОСТЬ"},{"style":"clause","text":"а"},{"style":"para","text":"б"}]}`); err != nil || title != "Доверенность" {
		t.Fatalf("fallback title: %v %q", err, title)
	}
}

func TestStubDraftIsValid(t *testing.T) {
	sys := "<norms>\n## ГК РФ, ст. 309. Общие положения об исполнении обязательств\nОбязательства должны исполняться надлежащим образом.\n</norms>"
	out, _, err := Complete(context.Background(), Stub{}, Request{Task: TaskDraft, System: sys, Messages: []Message{{Role: "user", Content: "договор хранения велосипеда"}}})
	if err != nil {
		t.Fatal(err)
	}
	title, blocks, err := ParseDraft(out)
	if err != nil {
		t.Fatalf("stub output must parse: %v\n%s", err, out)
	}
	if !strings.Contains(strings.ToLower(title), "хранения велосипеда") || !strings.Contains(out, "ст. 309 ГК РФ") || len(blocks) < 6 {
		t.Fatalf("stub draft: %q %d\n%s", title, len(blocks), out)
	}
}
