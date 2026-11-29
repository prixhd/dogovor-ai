package tmpl

import (
	"io"
	"strings"
)

// WriteTableDOCX writes a landscape DOCX with a title, a bordered table and
// optional notes after it (contract risk table, interest calculation).
func WriteTableDOCX(w io.Writer, title string, header []string, rows [][]string, notes ...string) error {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
		`<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>`)
	b.WriteString(para("Title", title, true))
	border := `<w:top w:val="single" w:sz="4" w:color="999999"/><w:left w:val="single" w:sz="4" w:color="999999"/><w:bottom w:val="single" w:sz="4" w:color="999999"/><w:right w:val="single" w:sz="4" w:color="999999"/><w:insideH w:val="single" w:sz="4" w:color="999999"/><w:insideV w:val="single" w:sz="4" w:color="999999"/>`
	b.WriteString(`<w:tbl><w:tblPr><w:tblW w:w="5000" w:type="pct"/><w:tblBorders>` + border + `</w:tblBorders></w:tblPr><w:tblGrid>`)
	for range header {
		b.WriteString(`<w:gridCol/>`)
	}
	b.WriteString(`</w:tblGrid>`)
	row := func(cells []string, bold bool) {
		b.WriteString(`<w:tr>`)
		if bold {
			b.WriteString(`<w:trPr><w:tblHeader/></w:trPr>`)
		}
		for i := range header {
			text := ""
			if i < len(cells) {
				text = cells[i]
			}
			b.WriteString(`<w:tc>` + para("Cell", text, bold) + `</w:tc>`)
		}
		b.WriteString(`</w:tr>`)
	}
	row(header, true)
	for _, r := range rows {
		row(r, false)
	}
	b.WriteString(`</w:tbl>`)
	for _, n := range notes {
		b.WriteString(para("Body", n, false))
	}
	b.WriteString(`<w:sectPr><w:pgSz w:w="16838" w:h="11906" w:orient="landscape"/><w:pgMar w:top="850" w:right="850" w:bottom="850" w:left="850" w:header="708" w:footer="708" w:gutter="0"/></w:sectPr></w:body></w:document>`)
	return writeDOCX(w, title, b.String())
}
