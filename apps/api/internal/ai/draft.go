package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/dogovor-ai/api/internal/tmpl"
)

// TaskDraft asks the model to draft a whole document from a description.
const TaskDraft Task = "draft"

// DraftPrompt prefixes the user's description in the drafting request.
const DraftPrompt = "Описание документа:"

// DraftFormat is the JSON the model must return for TaskDraft.
const DraftFormat = `{"title": "название документа", "blocks": [
  {"style": "title", "text": "ЗАГОЛОВОК ДОКУМЕНТА"},
  {"style": "subtitle", "text": "г. __________ «__» __________ 20__ г."},
  {"style": "para", "text": "вводный абзац о сторонах"},
  {"style": "heading", "text": "РАЗДЕЛ"},
  {"style": "clause", "text": "пункт раздела без номера"},
  {"style": "cols", "cols": ["реквизиты и подпись стороны 1", "реквизиты и подпись стороны 2"]}
]}`

// ParseDraft extracts a drafted document from the model output, assigns block
// ids (b1…bN) and validates it.
func ParseDraft(raw string) (string, []tmpl.Block, error) {
	var in struct {
		Title  string `json:"title"`
		Blocks []struct {
			Style string   `json:"style"`
			Text  string   `json:"text"`
			Cols  []string `json:"cols"`
		} `json:"blocks"`
	}
	if err := decodeJSON(raw, &in); err != nil {
		return "", nil, err
	}
	blocks := make([]tmpl.Block, 0, len(in.Blocks))
	for i, b := range in.Blocks {
		blk := tmpl.Block{ID: fmt.Sprintf("b%d", i+1), Style: strings.TrimSpace(b.Style), Text: plainText(b.Text)}
		if blk.Style == "heading" || blk.Style == "clause" {
			blk.Text = StripNumbering(blk.Text) // headings and clauses are numbered by the document
		}
		if blk.Style == "cols" {
			for _, c := range b.Cols {
				blk.Cols = append(blk.Cols, plainText(c))
			}
			blk.Text = ""
		}
		blocks = append(blocks, blk)
	}
	if err := tmpl.ValidateAIBlocks(blocks); err != nil {
		return "", nil, err
	}
	title := truncate(strings.TrimSpace(in.Title), 200)
	if title == "" {
		for _, b := range blocks {
			if b.Style == "title" {
				title = sentenceCase(truncate(b.Text, 200))
				break
			}
		}
	}
	if title == "" {
		return "", nil, errors.New("draft without a title")
	}
	return title, blocks, nil
}

// braces neutralises template placeholders: a drafted document is plain text.
var braces = strings.NewReplacer("{{", "{", "}}", "}")

func plainText(s string) string { return strings.TrimSpace(braces.Replace(s)) }

// sentenceCase turns "ДОВЕРЕННОСТЬ НА АВТО" into "Доверенность на авто".
func sentenceCase(s string) string {
	s = strings.ToLower(s)
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

// stubDraft builds a deterministic generic document from the description and
// cites the first norm the prompt offers (demo mode without a model).
func stubDraft(system, desc string) string {
	// The server prefixes the description for the model; the stub drops it.
	desc = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(desc), DraftPrompt))
	desc = strings.TrimRight(desc, ".!?")
	if desc == "" {
		desc = "документ"
	}
	title := sentenceCase(truncate(desc, 120))
	if !strings.HasPrefix(strings.ToLower(title), "договор") && !strings.HasPrefix(strings.ToLower(title), "доверенность") {
		title = "Договор: " + strings.ToLower(title)
	}
	norm := "ст. 309 ГК РФ"
	if m := normHeadRe.FindStringSubmatch(system); m != nil {
		norm = fmt.Sprintf("ст. %s %s РФ", m[2], m[1])
	}
	type blk struct {
		Style string   `json:"style"`
		Text  string   `json:"text,omitempty"`
		Cols  []string `json:"cols,omitempty"`
	}
	out := struct {
		Title  string `json:"title"`
		Blocks []blk  `json:"blocks"`
	}{Title: title, Blocks: []blk{
		{Style: "title", Text: strings.ToUpper(title)},
		{Style: "subtitle", Text: "г. __________ «__» __________ 20__ г."},
		{Style: "para", Text: "__________, именуемый в дальнейшем «Сторона 1», и __________, именуемый в дальнейшем «Сторона 2», заключили настоящий договор о нижеследующем."},
		{Style: "heading", Text: "ПРЕДМЕТ ДОГОВОРА"},
		{Style: "clause", Text: "Предмет договора: " + desc + "."},
		{Style: "clause", Text: "Существенные условия (предмет, сроки, цена) стороны определяют в настоящем договоре."},
		{Style: "heading", Text: "ПРАВА И ОБЯЗАННОСТИ СТОРОН"},
		{Style: "clause", Text: "Стороны исполняют обязательства надлежащим образом в соответствии с условиями договора и законом (" + norm + ")."},
		{Style: "clause", Text: "Сторона 1 обязуется __________."},
		{Style: "clause", Text: "Сторона 2 обязуется __________."},
		{Style: "heading", Text: "ЗАКЛЮЧИТЕЛЬНЫЕ ПОЛОЖЕНИЯ"},
		{Style: "clause", Text: "Договор вступает в силу с момента подписания и действует до полного исполнения обязательств."},
		{Style: "clause", Text: "Договор составлен в двух экземплярах, по одному для каждой стороны."},
		{Style: "para", Text: "(Демо-режим: ИИ-модель не подключена, документ собран по общей схеме. Проверьте и дополните условия.)"},
		{Style: "cols", Cols: []string{"Сторона 1\n__________ / __________", "Сторона 2\n__________ / __________"}},
	}}
	b, _ := json.Marshal(out)
	return string(b)
}
