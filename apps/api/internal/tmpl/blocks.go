package tmpl

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits for documents drafted by AI (no template behind them).
const (
	aiMinBlocks    = 3
	aiMaxBlocks    = 80
	aiMaxBlockText = 2000
	aiMaxTotalText = 40000
)

var aiStyles = map[string]bool{"title": true, "subtitle": true, "heading": true, "clause": true, "para": true, "cols": true}

// ValidateAIBlocks checks the body of an AI-drafted document: known styles,
// sane sizes, plain text only (no placeholders), unique ids.
func ValidateAIBlocks(blocks []Block) error {
	if len(blocks) < aiMinBlocks || len(blocks) > aiMaxBlocks {
		return fmt.Errorf("в документе должно быть от %d до %d блоков", aiMinBlocks, aiMaxBlocks)
	}
	ids := map[string]bool{}
	total := 0
	for _, b := range blocks {
		if b.ID == "" || ids[b.ID] {
			return fmt.Errorf("повторяется или пустой id блока %q", b.ID)
		}
		ids[b.ID] = true
		if !aiStyles[b.Style] {
			return fmt.Errorf("блок %s: недопустимый стиль %q", b.ID, b.Style)
		}
		texts := []string{b.Text}
		if b.Style == "cols" {
			if len(b.Cols) != 2 {
				return fmt.Errorf("блок %s: нужно ровно 2 колонки", b.ID)
			}
			texts = b.Cols
		}
		for _, t := range texts {
			n := utf8.RuneCountInString(t)
			if strings.TrimSpace(t) == "" {
				return fmt.Errorf("блок %s: пустой текст", b.ID)
			}
			if n > aiMaxBlockText {
				return fmt.Errorf("блок %s: текст длиннее %d символов", b.ID, aiMaxBlockText)
			}
			if strings.Contains(t, "{{") {
				return errors.New("в тексте документа нельзя использовать {{…}}")
			}
			total += n
		}
	}
	if total > aiMaxTotalText {
		return fmt.Errorf("документ длиннее %d символов", aiMaxTotalText)
	}
	return nil
}

// FromBlocks builds a template-less document definition: no questionnaire,
// only body blocks, so Render, Edits and DOCX work as for templates.
func FromBlocks(title string, blocks []Block) *Template {
	return &Template{Title: title, Body: blocks, Raw: true}
}
