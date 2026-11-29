package tmpl

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestWriteTableDOCX(t *testing.T) {
	var buf bytes.Buffer
	err := WriteTableDOCX(&buf, "Риски договора", []string{"Пункт", "Риск"}, [][]string{{"2.1. Неустойка", "Завышена & <спорна>"}})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		s := string(b)
		for _, want := range []string{"<w:tbl>", "Риски договора", "Пункт", "Завышена &amp; &lt;спорна&gt;"} {
			if !strings.Contains(s, want) {
				t.Errorf("document.xml lacks %q", want)
			}
		}
		return
	}
	t.Fatal("no word/document.xml")
}
