// Package articles renders article Markdown to safe HTML with a table of
// contents. Raw HTML is never rendered; links and images are limited to
// safe destinations.
package articles

import (
	"bytes"
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/text"
)

// Heading is a table-of-contents entry (## and ### headings).
type Heading struct {
	ID    string `json:"id"`
	Text  string `json:"text"`
	Level int    `json:"level"`
}

// Tables, strikethrough and autolinks; raw HTML stays off (goldmark default).
var md = goldmark.New(goldmark.WithExtensions(extension.Table, extension.Strikethrough, extension.Linkify))

var (
	// Links: http(s), mailto, same-site paths (not protocol-relative «//»), anchors.
	safeLink = regexp.MustCompile(`^(https?://|mailto:|/[^/]|/$|#)`)
	// Images: only files uploaded to this site (no third-party trackers, no
	// path tricks after the name).
	safeImage = regexp.MustCompile(`^/api/uploads/[a-f0-9]{32}\.(png|jpg|webp|gif)$`)
	// Ids the page itself uses next to the article text.
	reservedIDs = map[string]bool{"main": true, "make-doc": true}
)

// Render converts Markdown to HTML and collects ## / ### headings.
func Render(src string) (string, []Heading, error) {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	var toc []Heading
	used := map[string]int{}
	var images []ast.Node
	err := ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch v := n.(type) {
		case *ast.Heading:
			// The page title is the only h1: «#» in the text becomes a section.
			if v.Level == 1 {
				v.Level = 2
			}
			text := plain(v, source)
			id := uniqueID(slug(text), used)
			v.SetAttributeString("id", []byte(id))
			if (v.Level == 2 || v.Level == 3) && text != "" {
				toc = append(toc, Heading{ID: id, Text: text, Level: v.Level})
			}
		case *ast.Link:
			if !safeLink.Match(v.Destination) {
				v.Destination = []byte("#")
			}
		case *ast.AutoLink:
			if v.AutoLinkType != ast.AutoLinkEmail && !safeLink.Match(v.URL(source)) {
				images = append(images, v) // dropped below like an unsafe image
			}
		case *ast.Image:
			if !safeImage.Match(v.Destination) {
				images = append(images, v)
			}
		}
		return ast.WalkContinue, nil
	})
	if err != nil {
		return "", nil, err
	}
	for _, n := range images {
		if p := n.Parent(); p != nil {
			p.RemoveChild(p, n)
		}
	}
	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, source, doc); err != nil {
		return "", nil, err
	}
	return buf.String(), toc, nil
}

// plain is the text of a node without markup.
func plain(n ast.Node, source []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			switch t := c.(type) {
			case *ast.Text:
				b.Write(t.Segment.Value(source))
				if t.SoftLineBreak() {
					b.WriteByte(' ')
				}
			case *ast.String:
				b.Write(t.Value)
			case *ast.CodeSpan:
				for k := t.FirstChild(); k != nil; k = k.NextSibling() {
					if tx, ok := k.(*ast.Text); ok {
						b.Write(tx.Segment.Value(source))
					}
				}
				return ast.WalkSkipChildren, nil
			}
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(b.String()), " ")
}

// Excerpt is the first paragraph as plain text, cut to n characters.
func Excerpt(src string, n int) string {
	source := []byte(src)
	doc := md.Parser().Parse(text.NewReader(source))
	for c := doc.FirstChild(); c != nil; c = c.NextSibling() {
		if p, ok := c.(*ast.Paragraph); ok {
			s := plain(p, source)
			if utf8.RuneCountInString(s) <= n {
				return s
			}
			r := []rune(s)
			return strings.TrimSpace(string(r[:n])) + "…"
		}
	}
	return ""
}

var translit = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e", 'ж': "zh", 'з': "z", 'и': "i", 'й': "y",
	'к': "k", 'л': "l", 'м': "m", 'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u", 'ф': "f",
	'х': "h", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "sch", 'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

// slug turns a heading into an ASCII anchor: «Шаг первый» → «shag-pervyy».
func slug(s string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(s) {
		switch {
		case translit[r] != "" || r == 'ъ' || r == 'ь':
			b.WriteString(translit[r])
			dash = false
		case r >= 'a' && r <= 'z' || r >= '0' && r <= '9':
			b.WriteRune(r)
			dash = false
		default:
			if !dash && b.Len() > 0 {
				b.WriteByte('-')
				dash = true
			}
		}
	}
	out := strings.Trim(b.String(), "-")
	if out == "" {
		out = "razdel"
	}
	return out
}

// uniqueID returns id, or id-2, id-3… until it is neither used nor reserved.
func uniqueID(id string, used map[string]int) string {
	cand := id
	for n := 2; used[cand] > 0 || reservedIDs[cand]; n++ {
		cand = fmt.Sprintf("%s-%d", id, n)
	}
	used[cand]++
	return cand
}
