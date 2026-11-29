package tmpl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoSource(t *testing.T, slug string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(templatesDir(), slug+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func lineOf(src, needle string) int {
	for i, l := range strings.Split(src, "\n") {
		if strings.Contains(l, needle) {
			return i + 1
		}
	}
	return 0
}

func TestDiagnoseUnknownFieldHasLine(t *testing.T) {
	src := repoSource(t, "trudovoy-dogovor")
	start := strings.Index(src, "id: subject-1")
	end := start + strings.Index(src[start:], "\n")
	src = src[:start] + strings.Replace(src[start:end], "{{position}}", "{{employer.innn}}", 1) + src[end:]
	tp, diags := Diagnose([]byte(src))
	if tp != nil || len(diags) != 1 {
		t.Fatalf("want exactly one error, got %+v", diags)
	}
	if diags[0].Message != "поле employer.innn не объявлено" || diags[0].Line != lineOf(src, "id: subject-1") {
		t.Fatalf("diagnostic: %+v (want line %d)", diags[0], lineOf(src, "id: subject-1"))
	}
}

func TestDiagnoseYAMLSyntax(t *testing.T) {
	_, diags := Diagnose([]byte("slug: x\nsteps: [\n"))
	if len(diags) == 0 || diags[0].Line <= 0 || !strings.HasPrefix(diags[0].Message, "Строка") {
		t.Fatalf("syntax diagnostic: %+v", diags)
	}
}

func TestDiagnoseUnknownKey(t *testing.T) {
	src := strings.Replace(repoSource(t, "zaym"), "minutes: 5\n", "minutes: 5\ncolour: red\n", 1)
	_, diags := Diagnose([]byte(src))
	if len(diags) == 0 || !strings.Contains(diags[0].Message, "Неизвестный ключ «colour»") || diags[0].Line != lineOf(src, "colour: red") {
		t.Fatalf("unknown key: %+v", diags)
	}
}

func TestDiagnoseValidTemplate(t *testing.T) {
	for _, slug := range []string{"trudovoy-dogovor", "okazanie-uslug", "arenda-zhilya", "kuplya-prodazha", "zaym", "doverennost"} {
		tp, diags := Diagnose([]byte(repoSource(t, slug)))
		if tp == nil || len(diags) != 0 {
			t.Errorf("%s: %+v", slug, diags)
		}
	}
}

func TestValidateMessagesRussian(t *testing.T) {
	tp := validTemplate()
	tp.Body[0].Text = "{{nope}}"
	err := Validate(tp)
	if err == nil || !strings.Contains(err.Error(), "поле nope не объявлено") {
		t.Fatalf("message: %v", err)
	}
}

func TestDiagnoseYAMLMessagesInRussian(t *testing.T) {
	cases := map[string]string{
		"slug: x\ntitle: a: b\n":       "двоеточие",
		"slug: x\n\ttitle: y\n":        "табуляц",
		"slug: x\nversion: abc\n":      "ожидается число",
		"slug: x\nslug: y\n":           "указан дважды",
		"":                             "Шаблон пуст",
		"slug: \"x\ntitle: y\n":        "незакрыт",
		"steps:\n  - id: a\n   b: c\n": "отступ",
	}
	for src, want := range cases {
		_, diags := Diagnose([]byte(src))
		if len(diags) == 0 || !strings.Contains(diags[0].Message, want) {
			t.Errorf("%q: want %q in %+v", src, want, diags)
		}
		for _, d := range diags {
			for _, en := range []string{"not allowed", "cannot", "did not find", "found", "unmarshal", "already defined", "EOF"} {
				if strings.Contains(d.Message, en) {
					t.Errorf("%q: English left in %q", src, d.Message)
				}
			}
		}
	}
}

func TestDiagnoseRejectsSeveralDocuments(t *testing.T) {
	src := repoSource(t, "zaym") + "\n---\nslug: other\n"
	tp, diags := Diagnose([]byte(src))
	if tp != nil || len(diags) == 0 || !strings.Contains(diags[0].Message, "несколько документов") {
		t.Fatalf("multi-document: %+v", diags)
	}
}

func TestDiagnoseDescriptionErrorsHaveLines(t *testing.T) {
	src := strings.Replace(repoSource(t, "zaym"), "title: Договор займа с распиской", `title: ""`, 1)
	_, diags := Diagnose([]byte(src))
	if len(diags) == 0 || diags[0].Line != lineOf(src, `title: ""`) {
		t.Fatalf("title error line: %+v (want %d)", diags, lineOf(src, `title: ""`))
	}
	src = strings.Replace(repoSource(t, "zaym"), "slug: zaym", "slug: Zaym", 1)
	_, diags = Diagnose([]byte(src))
	if len(diags) == 0 || diags[0].Line != lineOf(src, "slug: Zaym") {
		t.Fatalf("slug error line: %+v", diags)
	}
}
