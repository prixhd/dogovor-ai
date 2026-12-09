package ai

import (
	"regexp"
	"strings"
	"unicode"

	"github.com/dogovor-ai/api/internal/tmpl"
)

// The model cites paragraph ids it read in the prompt, and often shifts them
// (seen on GigaChat-4, 09.12: by one or two, taking point numbers for ids, and
// once by four): a «delete» accepted by the user would then remove another
// paragraph than the one the finding is about.
// AlignFindings checks each finding against the paragraph text.

const (
	alignWindow   = 2 // neighbours: the usual shift is one or two paragraphs
	farExtra      = 3 // a far paragraph must beat the cited one by this much
	farMin        = 4 // and share at least this many words
	pointBonus    = 5 // the finding names the paragraph's own number
	minEditScore  = 2 // below this a delete/replace is not trusted
	stemRunes     = 5
	minWordRunes  = 5
	commonStemCut = 2 // a stem in more than 1/2 of the paragraphs says nothing
)

var (
	pointRef    = regexp.MustCompile(`(?i)(?:п\.|пункт\p{L}*)\s*(\d+(?:\.\d+)*)`)
	articleNext = regexp.MustCompile(`^[\s,]*(?:ст\.|стать)`)
	numPrefix   = regexp.MustCompile(`^\s*(\d+(?:\.\d+)*)\.?\s`)
)

// AlignFindings moves a finding to a neighbouring paragraph when that one
// clearly matches it better (shared words, or the point number the finding
// names), and turns a delete/replace into advice when no paragraph clearly
// matches: no button is better than removing the wrong paragraph.
func AlignFindings(findings []Finding, blocks []tmpl.Block) []Finding {
	if len(blocks) == 0 {
		return findings
	}
	idx := make(map[string]int, len(blocks))
	stems := make([]map[string]bool, len(blocks))
	nums := make([]string, len(blocks))
	df := map[string]int{}
	for i, b := range blocks {
		idx[b.ID] = i
		stems[i] = stemSet(b.Text)
		for s := range stems[i] {
			df[s]++
		}
		if m := numPrefix.FindStringSubmatch(b.Text); m != nil {
			nums[i] = m[1]
		}
	}
	common := func(s string) bool { return len(blocks) >= 4 && df[s]*commonStemCut > len(blocks) }

	out := make([]Finding, len(findings))
	for k, f := range findings {
		out[k] = f
		at, ok := idx[f.Block]
		if !ok {
			continue
		}
		fs := stemSet(f.Risk + " " + f.Suggestion + " " + f.Text)
		points := pointRefs(f.Risk + " " + f.Suggestion)
		score := func(i int) int {
			n := 0
			for s := range fs {
				if stems[i][s] && !common(s) {
					n++
				}
			}
			if nums[i] != "" && points[nums[i]] {
				n += pointBonus
			}
			return n
		}
		own := score(at)
		best, bestScore := at, own
		for i := range blocks {
			if i == at {
				continue
			}
			sc := score(i)
			// A far paragraph needs stronger evidence than a neighbour,
			// unless the finding names its point number.
			need := max(own+minEditScore, 2*own)
			if i < at-alignWindow || i > at+alignWindow {
				need = max(own+farExtra, 3*own, farMin)
				if nums[i] != "" && points[nums[i]] {
					need = max(own+minEditScore, 2*own)
				}
			}
			if sc >= need && sc > bestScore {
				best, bestScore = i, sc
			}
		}
		if best != at {
			out[k].Block, own = blocks[best].ID, bestScore
		}
		if (f.Op == "delete" || f.Op == "replace") && own < minEditScore {
			out[k].Op, out[k].Text = "none", ""
		}
	}
	return out
}

// stemSet lowercases text and keeps the first runes of its longer words: a
// crude stem that survives Russian endings («неустойку», «неустойка»).
func stemSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		r := []rune(w)
		if len(r) < minWordRunes {
			continue
		}
		out[string(r[:stemRunes])] = true
	}
	return out
}

// pointRefs collects contract point numbers the text names («п. 4»,
// «пункт 4.1»), skipping law references («п. 1 ст. 330 ГК РФ»).
func pointRefs(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range pointRef.FindAllStringSubmatchIndex(s, -1) {
		if articleNext.MatchString(s[m[1]:]) {
			continue
		}
		out[strings.TrimSuffix(s[m[2]:m[3]], ".")] = true
	}
	return out
}
