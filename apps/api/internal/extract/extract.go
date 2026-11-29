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

// PDFToText extracts text from a PDF; replaced in tests.
var PDFToText = func(ctx context.Context, data []byte) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "pdftotext", "-q", "-enc", "UTF-8", "-", "-")
	cmd.Stdin = bytes.NewReader(data)
	out, err := cmd.Output()
	return string(out), err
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
	// Paragraphs are <w:p>; text runs are <w:t>; tabs and breaks become spaces.
	var b strings.Builder
	dec := xml.NewDecoder(bytes.NewReader(body))
	inText := false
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
			case "t":
				inText = true
			case "tab", "br":
				b.WriteByte(' ')
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inText = false
			case "p":
				b.WriteByte('\n')
			}
		case xml.CharData:
			if inText {
				b.Write(t)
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
	out = strings.ReplaceAll(out, "\f", "\n")
	if strings.TrimSpace(out) == "" {
		return "", ErrScan
	}
	return out, nil
}

// plainText accepts UTF-8 (with or without BOM) and Windows-1251; binary
// data (NUL bytes) is not text.
func plainText(data []byte) (string, error) {
	if bytes.IndexByte(data, 0) >= 0 {
		return "", ErrUnsupported
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if utf8.Valid(data) {
		return strings.ReplaceAll(string(data), "\r", ""), nil
	}
	s, err := charmap.Windows1251.NewDecoder().Bytes(data)
	if err != nil {
		return "", ErrUnsupported
	}
	return strings.ReplaceAll(string(s), "\r", ""), nil
}
