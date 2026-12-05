package tmpl

import (
	"strings"
	"testing"
)

func TestEvalCond(t *testing.T) {
	d := Data{"probation": true, "kind": "remote", "empty": "", "n": 3.0, "off": false}
	cases := map[string]bool{
		"":                            true,
		"probation":                   true,
		"!probation":                  false,
		"off":                         false,
		"!off":                        true,
		"missing":                     false,
		"empty":                       false,
		"kind == remote":              true,
		"kind != remote":              false,
		"kind == 'office'":            false,
		"n == 3":                      true,
		"probation && kind == remote": true,
		"off || kind == remote":       true,
		"off && probation":            false,
	}
	for expr, want := range cases {
		if got := evalCond(expr, d); got != want {
			t.Errorf("evalCond(%q) = %v, want %v", expr, got, want)
		}
	}
}

// CondFields names the form fields a condition depends on, so the AI editor
// can tell a clause that a form switch controls (client's edits, 05.12).
func TestCondFields(t *testing.T) {
	cases := map[string][]string{
		"":                               nil,
		"probation":                      {"probation"},
		"!probation":                     {"probation"},
		"format == access":               {"format"},
		"a && !b || c != 'x y'":          {"a", "b", "c"},
		"owner.kind == org || probation": {"owner.kind", "probation"},
	}
	for expr, want := range cases {
		got := CondFields(expr)
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Errorf("CondFields(%q) = %v, want %v", expr, got, want)
		}
	}
}
