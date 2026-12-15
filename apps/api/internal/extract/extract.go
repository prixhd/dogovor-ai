// Package extract turns an uploaded contract (DOCX, PDF or TXT) into plain
// text. The file type is detected by content, never by name, and every parser
// is bounded: the upload is untrusted input.
package extract

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/xml"
	"errors"
	"io"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
)

// Errors with a user-facing meaning (the server maps them to messages).
var (
	ErrUnsupported    = errors.New("unsupported file type")
	ErrCorrupt        = errors.New("corrupt file")
	ErrNoText         = errors.New("no text")
	ErrScan           = errors.New("pdf without a text layer")
	ErrPDFUnavailable = errors.New("pdftotext is not installed")
)

// maxXML bounds the unpacked word/document.xml (zip bombs).
const maxXML = 20 << 20

// maxPDFText bounds pdftotext output; pdfSlots bounds parallel runs.
const maxPDFText = 4 << 20

var pdfSlots = make(chan struct{}, 2)

// PDFToText extracts text from a PDF; replaced in tests.
var PDFToText = func(ctx context.Context, data []byte) (string, error) {
	select {
	case pdfSlots <- struct{}{}:
		defer func() { <-pdfSlots }()
	case <-ctx.Done():
		return "", ctx.Err()
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-q", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	out := &capped{max: maxPDFText}
	cmd.Stdout = out
	err := cmd.Run()
	if out.over {
		return "", ErrCorrupt
	}
	return out.b.String(), err
}

// capped keeps at most max bytes and remembers that more was written.
type capped struct {
	b    bytes.Buffer
	max  int
	over bool
}

func (c *capped) Write(p []byte) (int, error) {
	if c.b.Len()+len(p) > c.max {
		c.over = true
		return 0, errors.New("output too large")
	}
	return c.b.Write(p)
}

// Text returns the contract text: one paragraph per line.
func Text(ctx context.Context, data []byte) (string, error) {
	var raw string
	var err error
	switch {
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		raw, err = docxText(data)
	case bytes.HasPrefix(data, []byte("%PDF-")):
		raw, err = pdfText(ctx, data)
	default:
		raw, err = plainText(data)
	}
	if err != nil {
		return "", err
	}
	raw = strings.ReplaceAll(raw, "\x00", "")
	text := strings.Join(Paragraphs(raw), "\n")
	if text == "" {
		return "", ErrNoText
	}
	return text, nil
}

// Paragraphs splits text into non-empty lines with collapsed whitespace.
func Paragraphs(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		if p := strings.Join(strings.Fields(line), " "); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func docxText(data []byte) (string, error) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", ErrCorrupt
	}
	var doc *zip.File
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			doc = f
		}
	}
	if doc == nil {
		return "", ErrUnsupported
	}
	rc, err := doc.Open()
	if err != nil {
		return "", ErrCorrupt
	}
	defer func() { _ = rc.Close() }()
	body, err := io.ReadAll(io.LimitReader(rc, maxXML+1))
	if err != nil || len(body) > maxXML {
		return "", ErrCorrupt
	}
	// Paragraphs are <w:p>; a run <w:r> holds <w:t> text, tabs and breaks.
	// Hidden runs (<w:vanish/>) and <mc:Fallback> copies are skipped: a
	// counterparty must not hide text that the reader of the contract never sees.
	var b, run strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(body))
	inText, hidden, fallback := false, false, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return "", ErrCorrupt
		}
		switch t := tok.(type) {
		case xml.StartElement:
			switch t.Name.Local {
			case "Fallback":
				fallback++
			case "r":
				run.Reset()
				hidden = false
			case "vanish", "specVanish":
				hidden = true
			case "t":
				inText = true
			case "tab", "br":
				run.WriteByte(' ')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "Fallback":
				fallback--
			case "t":
				inText = false
			case "r":
				if !hidden && fallback == 0 {
					b.WriteString(run.String())
				}
				run.Reset()
			case "p":
				if fallback == 0 {
					b.WriteByte('\n')
				}
			}
		case xml.CharData:
			if inText {
				run.Write(t)
			}
		}
	}
	return b.String(), nil
}

func pdfText(ctx context.Context, data []byte) (string, error) {
	out, err := PDFToText(ctx, data)
	if errors.Is(err, exec.ErrNotFound) {
		return "", ErrPDFUnavailable
	}
	if err != nil {
		return "", ErrCorrupt
	}
	// pdftotext appends one form feed after the final page. An empty page
	// before that can be a scan. Reject it instead of reviewing a partial file.
	pages := strings.Split(strings.TrimSuffix(out, "\f"), "\f")
	for _, page := range pages {
		if strings.TrimSpace(page) == "" {
			return "", ErrScan
		}
	}
	return strings.Join(pages, "\n"), nil
}

// plainText accepts UTF-8 (with or without BOM) and Windows-1251; binary
// data (NUL bytes) is not text.
func plainText(data []byte) (string, error) {
	if bytes.IndexByte(data, 0) >= 0 {
		return "", ErrUnsupported
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	text := string(data)
	if !utf8.Valid(data) {
		s, err := charmap.Windows1251.NewDecoder().Bytes(data)
		if err != nil {
			return "", ErrUnsupported
		}
		text = string(s)
	}
	if !looksLikeText(text) {
		return "", ErrUnsupported
	}
	return strings.ReplaceAll(text, "\r", ""), nil
}

// looksLikeText rejects binary data that happens to have no NUL bytes
// (encrypted or compressed files): real text is mostly letters and spaces.
func looksLikeText(s string) bool {
	total, odd := 0, 0
	for _, r := range s {
		total++
		if r == '\n' || r == '\r' || r == '\t' {
			continue
		}
		if unicode.IsControl(r) || r == utf8.RuneError || (r >= 0x80 && r < 0xA0) {
			odd++
		}
	}
	return total > 0 && odd*100 <= total
}
