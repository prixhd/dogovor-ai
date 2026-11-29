package tmpl

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Diagnostic is a template problem shown in the admin editor.
type Diagnostic struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
	Warning bool   `json:"warning,omitempty"`
}

var (
	yamlLineRe   = regexp.MustCompile(`line (\d+): (.*)`)
	unknownKeyRe = regexp.MustCompile(`field (\S+) not found in type`)
	dupKeyRe     = regexp.MustCompile(`mapping key "([^"]+)" already defined`)
)

// yamlTranslations maps common yaml.v3 messages to plain Russian.
var yamlTranslations = []struct {
	re  *regexp.Regexp
	msg string
}{
	{regexp.MustCompile(`mapping values are not allowed`), "двоеточие в неожиданном месте: возьмите текст в кавычки"},
	{regexp.MustCompile(`tab character|cannot start any token`), "недопустимый символ (часто табуляция): для отступов используйте пробелы"},
	{regexp.MustCompile(`into int|into float`), "здесь ожидается число"},
	{regexp.MustCompile(`into bool`), "здесь ожидается true или false"},
	{regexp.MustCompile(`unexpected end of stream|did not find expected node content|could not find expected`), "незакрытая кавычка или скобка"},
	{regexp.MustCompile(`did not find expected '-' indicator|did not find expected key|block (mapping|sequence) entries`), "нарушен отступ или структура списка: сверьте отступы со строками выше"},
	{regexp.MustCompile(`cannot unmarshal`), "значение не того типа (например, список вместо строки)"},
}

func translateYAML(msg string) string {
	if m := dupKeyRe.FindStringSubmatch(msg); m != nil {
		return fmt.Sprintf("ключ «%s» указан дважды", m[1])
	}
	for _, t := range yamlTranslations {
		if t.re.MatchString(msg) {
			return t.msg
		}
	}
	return "нарушена разметка: проверьте кавычки, скобки и отступы"
}

// Diagnose parses and validates a template source and reports every problem
// in Russian with a line number when one can be determined.
func Diagnose(source []byte) (*Template, []Diagnostic) {
	if len(bytes.TrimSpace(source)) == 0 {
		return nil, []Diagnostic{{Message: "Шаблон пуст"}}
	}
	dec := yaml.NewDecoder(bytes.NewReader(source))
	dec.KnownFields(true)
	var t Template
	if err := dec.Decode(&t); err != nil {
		return nil, yamlDiagnostics(err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, []Diagnostic{{Message: "В тексте несколько документов (---): оставьте один шаблон"}}
	}
	err := Validate(&t)
	if err == nil {
		return &t, nil
	}
	src := string(source)
	var out []Diagnostic
	for _, e := range unwrapAll(err) {
		var ve *ValidationError
		if errors.As(e, &ve) {
			out = append(out, Diagnostic{Line: findRefLine(src, ve.Ref), Message: ve.Message})
		} else {
			out = append(out, Diagnostic{Message: e.Error()})
		}
	}
	return nil, out
}

func unwrapAll(err error) []error {
	if j, ok := err.(interface{ Unwrap() []error }); ok {
		return j.Unwrap()
	}
	return []error{err}
}

// yamlDiagnostics translates yaml.v3 errors ("yaml: line 3: ...", type
// errors with one line per problem).
func yamlDiagnostics(err error) []Diagnostic {
	var out []Diagnostic
	for _, line := range strings.Split(err.Error(), "\n") {
		m := yamlLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		msg := m[2]
		if k := unknownKeyRe.FindStringSubmatch(msg); k != nil {
			out = append(out, Diagnostic{Line: n, Message: fmt.Sprintf("Строка %d: Неизвестный ключ «%s»", n, k[1])})
			continue
		}
		out = append(out, Diagnostic{Line: n, Message: fmt.Sprintf("Строка %d: %s", n, translateYAML(msg))})
	}
	if len(out) == 0 {
		out = append(out, Diagnostic{Message: "Ошибка разметки: " + translateYAML(err.Error())})
	}
	return out
}

// findRefLine returns the 1-based line of the first "id: <ref>" (or a list
// item "- <ref>") in the source, or 0.
func findRefLine(src, ref string) int {
	if ref == "" {
		return 0
	}
	if key, ok := strings.CutPrefix(ref, "@"); ok { // top-level key of the description
		keyRe := regexp.MustCompile(`^` + regexp.QuoteMeta(key) + `:`)
		for i, l := range strings.Split(src, "\n") {
			if keyRe.MatchString(l) {
				return i + 1
			}
		}
		return 0
	}
	idRe := regexp.MustCompile(`(?:\bid:\s*|-\s+)` + regexp.QuoteMeta(ref) + `(?:[\s,}]|$)`)
	for i, l := range strings.Split(src, "\n") {
		if idRe.MatchString(l) {
			return i + 1
		}
	}
	return 0
}
