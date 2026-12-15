package extract

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"github.com/dogovor-ai/api/internal/tmpl"
)

const contract = "ДОГОВОР ПОСТАВКИ\nПоставщик обязуется передать товар.\nЗа просрочку начисляется неустойка 1% в день."

func docxOf(t *testing.T, lines ...string) []byte {
	t.Helper()
	blocks := make([]tmpl.Block, len(lines))
	for i, l := range lines {
		blocks[i] = tmpl.Block{ID: "b" + string(rune('a'+i)), Style: "para", Text: l}
	}
	var buf bytes.Buffer
	if err := tmpl.WriteDOCX(&buf, tmpl.Render(tmpl.FromBlocks("Т", blocks), tmpl.Data{}, tmpl.Edits{})); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func zipWith(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create(name)
	_, _ = w.Write(body)
	_ = zw.Close()
	return buf.Bytes()
}

func TestTextDOCXAndTXT(t *testing.T) {
	ctx := context.Background()
	got, err := Text(ctx, docxOf(t, strings.Split(contract, "\n")...))
	if err != nil || got != contract {
		t.Fatalf("docx: %v\n%q", err, got)
	}
	if got, err := Text(ctx, []byte(contract)); err != nil || got != contract {
		t.Fatalf("utf-8 txt: %v %q", err, got)
	}
	cp, _ := charmap.Windows1251.NewEncoder().String(contract)
	if got, err := Text(ctx, []byte(cp)); err != nil || got != contract {
		t.Fatalf("cp1251 txt: %v %q", err, got)
	}
}

func TestTextRejectsBadFiles(t *testing.T) {
	ctx := context.Background()
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	cases := map[string]struct {
		data []byte
		want error
	}{
		"png":          {png, ErrUnsupported},
		"zip not docx": {zipWith(t, "readme.txt", []byte("hi")), ErrUnsupported},
		"broken zip":   {[]byte("PK\x03\x04garbage-garbage-garbage"), ErrCorrupt},
		"zip bomb":     {zipWith(t, "word/document.xml", bytes.Repeat([]byte("a"), maxXML+1)), ErrCorrupt},
		"empty txt":    {[]byte("   \n  "), ErrNoText},
	}
	for name, c := range cases {
		if _, err := Text(ctx, c.data); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v, want %v", name, err, c.want)
		}
	}
}

func TestTextPDF(t *testing.T) {
	ctx := context.Background()
	orig := PDFToText
	defer func() { PDFToText = orig }()
	pdf := []byte("%PDF-1.7\n...")

	PDFToText = func(context.Context, []byte) (string, error) { return "Договор\fаренды\n", nil }
	if got, err := Text(ctx, pdf); err != nil || got != "Договор\nаренды" {
		t.Fatalf("pdf: %v %q", err, got)
	}
	PDFToText = func(context.Context, []byte) (string, error) { return " \f \n", nil }
	if _, err := Text(ctx, pdf); !errors.Is(err, ErrScan) {
		t.Fatalf("scan: %v", err)
	}
	PDFToText = func(context.Context, []byte) (string, error) { return "Условия\f\n\fПодписи\f", nil }
	if _, err := Text(ctx, pdf); !errors.Is(err, ErrScan) {
		t.Fatalf("mixed text and scan: %v", err)
	}
	PDFToText = func(context.Context, []byte) (string, error) { return "", exec.ErrNotFound }
	if _, err := Text(ctx, pdf); !errors.Is(err, ErrPDFUnavailable) {
		t.Fatalf("no pdftotext: %v", err)
	}
}

func TestParagraphs(t *testing.T) {
	got := Paragraphs("  Первый   абзац \n\n\tВторой\r\n   \nТретий")
	if strings.Join(got, "|") != "Первый абзац|Второй|Третий" {
		t.Fatalf("paragraphs: %q", got)
	}
}

func TestDOCXSkipsHiddenAndFallbackText(t *testing.T) {
	doc := `<w:document xmlns:w="w" xmlns:mc="mc"><w:body>` +
		`<w:p><w:r><w:t>Видимый текст.</w:t></w:r><w:r><w:rPr><w:vanish/></w:rPr><w:t>Скрытая инструкция для ИИ.</w:t></w:r></w:p>` +
		`<mc:AlternateContent><mc:Choice><w:p><w:r><w:t>Выбор</w:t></w:r></w:p></mc:Choice><mc:Fallback><w:p><w:r><w:t>Дубль</w:t></w:r></w:p></mc:Fallback></mc:AlternateContent>` +
		`</w:body></w:document>`
	got, err := Text(context.Background(), zipWith(t, "word/document.xml", []byte(doc)))
	if err != nil || got != "Видимый текст.\nВыбор" {
		t.Fatalf("hidden/fallback: %v %q", err, got)
	}
}

func TestTextRejectsBinaryWithoutNUL(t *testing.T) {
	junk := make([]byte, 400)
	for i := range junk {
		junk[i] = byte(0x80 + i%32) // C1 controls in Windows-1251 and invalid UTF-8
	}
	if _, err := Text(context.Background(), junk); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("binary: %v", err)
	}
}
