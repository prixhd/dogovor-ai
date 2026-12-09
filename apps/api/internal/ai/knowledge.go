package ai

import (
	"bufio"
	"fmt"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"
)

// Chunk is one article excerpt from knowledge/*.md.
type Chunk struct {
	Ref   string // "ст. 70 ТК РФ"
	Code  string // "ТК РФ"
	Num   string // "70"
	Title string
	Text  string
	// search holds extra search words (lines "Поиск: …"), not shown to the model.
	search string
	stems  map[string]bool
}

// Knowledge is the in-memory norms index (small: plain keyword search).
type Knowledge struct {
	Chunks []Chunk
	byRef  map[string]*Chunk
	df     map[string]int
}

// headRe matches a fragment heading: «## ГК РФ, ст. 9. Title» for a code
// (ТК, ГК, НК, ЖК), «## 152-ФЗ, ст. 9. Title» for the personal data law and
// «## ЗоЗПП, ст. 18. Title» for the consumer protection law.
var headRe = regexp.MustCompile(`^##\s*(?:(ТК|ГК|НК|ЖК)\s*РФ|(152-ФЗ)|(ЗоЗПП)),\s*ст\.\s*(\d+(?:\.\d+)?)\.\s+(.+)$`)

// lawCode names the source of a match: «ГК РФ» for a code, «152-ФЗ» for the
// personal data law, «ЗоЗПП» for the consumer protection law.
func lawCode(code, pdLaw, consumerLaw string) string {
	switch {
	case pdLaw != "":
		return "152-ФЗ"
	case consumerLaw != "":
		return "ЗоЗПП"
	}
	return strings.ToUpper(code) + " РФ"
}

// LoadKnowledge parses every markdown file in dir.
func LoadKnowledge(dir string) (*Knowledge, error) {
	files, err := filepath.Glob(filepath.Join(dir, "*.md"))
	if err != nil {
		return nil, err
	}
	k := &Knowledge{byRef: map[string]*Chunk{}, df: map[string]int{}}
	for _, f := range files {
		fh, err := os.Open(f)
		if err != nil {
			return nil, err
		}
		sc := bufio.NewScanner(fh)
		var cur *Chunk
		flush := func() {
			if cur != nil {
				cur.Text = strings.TrimSpace(cur.Text)
				k.Chunks = append(k.Chunks, *cur)
			}
		}
		for sc.Scan() {
			line := sc.Text()
			if m := headRe.FindStringSubmatch(line); m != nil {
				flush()
				code := lawCode(m[1], m[2], m[3])
				cur = &Chunk{Ref: fmt.Sprintf("ст. %s %s", m[4], code), Code: code, Num: m[4], Title: strings.TrimSpace(m[5])}
				continue
			}
			if strings.HasPrefix(line, "#") {
				flush()
				cur = nil
				continue
			}
			if cur != nil {
				// "Поиск: …" lists everyday words people use for the article:
				// they help the search and never reach the prompt as norm text.
				if kw, ok := strings.CutPrefix(line, "Поиск:"); ok {
					cur.search += kw + " "
					continue
				}
				cur.Text += line + "\n"
			}
		}
		flush()
		_ = fh.Close()
	}
	for i := range k.Chunks {
		c := &k.Chunks[i]
		c.stems = stems(c.Title + " " + c.Title + " " + c.Text + " " + c.search)
		for s := range c.stems {
			k.df[s]++
		}
		k.byRef[c.Ref] = c
	}
	return k, nil
}

var stop = map[string]bool{"котор": true, "такой": true, "може": true, "если": true, "что": true, "как": true, "для": true, "или": true, "это": true, "при": true, "его": true, "она": true, "они": true, "нужн": true, "можн": true, "ли": true}

// stems returns crude Russian stems (first 5 runes of words with 3+ runes).
func stems(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		r := []rune(strings.ReplaceAll(w, "ё", "е"))
		if len(r) < 3 {
			continue
		}
		if len(r) > 5 {
			r = r[:5]
		}
		if st := string(r); !stop[st] {
			out[st] = true
		}
	}
	return out
}

// Search returns up to k chunks ranked by idf-weighted stem overlap.
func (k *Knowledge) Search(q string, n int) []Chunk {
	// Sum the words in a fixed order: float addition is not associative, and
	// map order would let ties flip between runs.
	qs := slices.Sorted(maps.Keys(stems(q)))
	type scored struct {
		c Chunk
		s float64
	}
	var res []scored
	total := float64(len(k.Chunks))
	for _, c := range k.Chunks {
		var s float64
		for _, st := range qs {
			if c.stems[st] {
				s += math.Log(1 + total/float64(k.df[st]))
			}
			if strings.Contains(strings.ToLower(c.Title), st) {
				s += 1.5
			}
		}
		if s > 0 {
			res = append(res, scored{c, s})
		}
	}
	sort.SliceStable(res, func(i, j int) bool { return res[i].s > res[j].s })
	out := make([]Chunk, 0, n)
	for i := 0; i < len(res) && i < n; i++ {
		out = append(out, res[i].c)
	}
	return out
}

// Citation is an article reference found in model output.
type Citation struct {
	Ref      string `json:"ref"`
	Title    string `json:"title"`
	Verified bool   `json:"verified"`
}

// citeRe finds «ст. N ГК РФ» (ТК, ГК, НК, ЖК), the ways texts name an article
// of 152-ФЗ: «ст. 9 152-ФЗ», «статья 9 Федерального закона № 152-ФЗ», «ст. 9
// Закона от 27.07.2006 N 152-ФЗ», «ст. 9 Федерального закона "О персональных
// данных"», «ст. 9 ФЗ № 152-ФЗ», and the ways texts name an article of the
// consumer protection law (see zppLaw). Only the 2006 law: other years reuse
// the number. The law's part needs a space after the article number, so «ст.
// 9152-ФЗ» is not read as «ст. 9 152-ФЗ».
var citeRe = regexp.MustCompile(`(?i)(?:ст\.|стать[яиюеё]й?)\s*(\d+(?:\.\d+)?)(?:\s*(ТК|ГК|НК|ЖК)\s*РФ|\s+(` + pdLaw + `)|\s+(` + zppLaw + `))`)

// pdLaw is the personal data law named after an article number.
const pdLaw = `(?:(?:Федерального\s+)?закона\s*(?:[«"„“]О\s+персональных\s+данных[»"“”]\s*)?(?:от\s*27\.07\.2006\s*(?:г\.\s*)?)?|ФЗ\s*)?(?:№|N)?\s*152[-‑–\s]?ФЗ` +
	`|(?:Федерального\s+)?закона\s*[«"„“]О\s+персональных\s+данных[»"“”]`

// zppLaw is the consumer protection law (Law of the RF of 07.02.1992 № 2300-1)
// named after an article number: «ЗоЗПП», «Закона о защите прав потребителей»,
// «Закона РФ "О защите прав потребителей"», «Закона РФ от 07.02.1992 № 2300-1».
// Only the 1992 law: the number 2300-1 is not reused, but the date is checked
// when given.
const zppLaw = `ЗоЗПП` +
	`|(?:Федерального\s+)?закона(?:\s+РФ)?\s*(?:от\s*07\.02\.1992\s*(?:г\.\s*)?)?` +
	`(?:(?:№|N)\s*2300[-‑–\s]?1|[«"„“]?о\s+защите\s+прав\s+потребителей[»"“”]?)`

// Citations extracts article references and checks them against the base.
func (k *Knowledge) Citations(text string) []Citation {
	seen := map[string]bool{}
	var out []Citation
	for _, m := range citeRe.FindAllStringSubmatch(text, -1) {
		ref := fmt.Sprintf("ст. %s %s", m[1], lawCode(m[2], m[3], m[4]))
		if seen[ref] {
			continue
		}
		seen[ref] = true
		c := Citation{Ref: ref}
		if ch, ok := k.byRef[ref]; ok {
			c.Verified, c.Title = true, ch.Title
		}
		out = append(out, c)
	}
	return out
}

// Format renders chunks for the prompt.
func Format(chunks []Chunk) string {
	var b strings.Builder
	for _, c := range chunks {
		fmt.Fprintf(&b, "## %s, ст. %s. %s\n%s\n\n", c.Code, c.Num, c.Title, c.Text)
	}
	return b.String()
}
