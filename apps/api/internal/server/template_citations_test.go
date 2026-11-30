package server

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// Every article cited in the repository templates — in the document text,
// clause hints and field hints — must be in the norms base (knowledge/):
// legal references are never invented (CLAUDE.md).
func TestRepoTemplatesCiteOnlyKnownArticles(t *testing.T) {
	reg, err := tmpl.LoadDir(repoTemplates)
	if err != nil {
		t.Fatal(err)
	}
	kb, err := ai.LoadKnowledge(filepath.Join("..", "..", "..", "..", "knowledge"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tp := range reg.List() {
		var b strings.Builder
		for _, blk := range tp.Body {
			b.WriteString(blk.Text + "\n" + blk.Hint + "\n")
			for _, c := range blk.Cols {
				b.WriteString(c + "\n")
			}
		}
		for _, f := range tp.Fields() {
			b.WriteString(f.Label + "\n" + f.Hint + "\n")
		}
		text := multiCiteRe.ReplaceAllString(b.String(), "$1 $3 РФ, ст. $2 $3 РФ")
		cites := kb.Citations(text)
		for _, c := range cites {
			if !c.Verified {
				t.Errorf("%s: %s is not in the norms base", tp.Slug, c.Ref)
			}
		}
		if len(cites) == 0 && tp.Slug != "akt-priema-peredachi" {
			t.Errorf("%s cites no articles: the citation pattern may not match", tp.Slug)
		}
	}
}
