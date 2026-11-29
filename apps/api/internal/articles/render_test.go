package articles

import (
	"strings"
	"testing"
)

func TestRenderTocAndFormatting(t *testing.T) {
	md := "Вступление.\n\n## Как составить договор\n\nТекст **жирный**.\n\n### Шаг первый\n\n- пункт\n- пункт\n\n> цитата\n\n## Подписание\n\n1. раз\n"
	html, toc, err := Render(md)
	if err != nil {
		t.Fatal(err)
	}
	if len(toc) != 3 || toc[0].Level != 2 || toc[1].Level != 3 || toc[0].Text != "Как составить договор" {
		t.Fatalf("toc: %+v", toc)
	}
	for _, want := range []string{`<h2 id="` + toc[0].ID + `">`, "<strong>жирный</strong>", "<ul>", "<blockquote>", "<ol>"} {
		if !strings.Contains(html, want) {
			t.Errorf("html lacks %q:\n%s", want, html)
		}
	}
	if toc[0].ID == toc[2].ID || toc[0].ID == "" {
		t.Fatalf("ids must be unique and non-empty: %+v", toc)
	}
}

func TestRenderIsSafe(t *testing.T) {
	md := "<script>alert(1)</script>\n\n[ссылка](javascript:alert(1)) и ![x](data:image/png;base64,AAAA)\n\n<img src=x onerror=alert(1)>\n\n[нормальная](https://example.com)"
	html, _, err := Render(md)
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"<script", "javascript:", "onerror", "data:image"} {
		if strings.Contains(html, bad) {
			t.Errorf("unsafe %q in:\n%s", bad, html)
		}
	}
	if !strings.Contains(html, `href="https://example.com"`) {
		t.Errorf("normal link lost:\n%s", html)
	}
}

func TestExcerpt(t *testing.T) {
	got := Excerpt("## Заголовок\n\nПервый **абзац** со [ссылкой](https://x.ru) и `кодом`.\n\nВторой абзац.", 40)
	if got != "Первый абзац со ссылкой и кодом." {
		t.Fatalf("excerpt: %q", got)
	}
	if got := Excerpt(strings.Repeat("слово ", 100), 20); len([]rune(got)) > 21 || !strings.HasSuffix(got, "…") {
		t.Fatalf("cut: %q", got)
	}
}
