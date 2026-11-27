package tmpl

import (
	"bytes"
	"errors"
	"fmt"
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
)

// Diagnose parses and validates a template source and reports every problem
// in Russian with a line number when one can be determined.
func Diagnose(source []byte) (*Template, []Diagnostic) {
	dec := yaml.NewDecoder(bytes.NewReader(source))
	dec.KnownFields(true)
	var t Template
	if err := dec.Decode(&t); err != nil {
		return nil, yamlDiagnostics(err)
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
		out = append(out, Diagnostic{Line: n, Message: fmt.Sprintf("Строка %d: ошибка разметки: %s", n, msg)})
	}
	if len(out) == 0 {
		out = append(out, Diagnostic{Message: "Ошибка разметки: " + err.Error()})
	}
	return out
}

// findRefLine returns the 1-based line of the first "id: <ref>" (or a list
// item "- <ref>") in the source, or 0.
func findRefLine(src, ref string) int {
	if ref == "" {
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
