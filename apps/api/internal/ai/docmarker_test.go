package ai

import (
	"strings"
	"testing"
)

func TestDocMarker(t *testing.T) {
	for in, want := range map[string]string{
		"Ответ.\n[[DOC:pretenziya]]":              "pretenziya",
		"Ответ. [[ DOC : arenda-pomeshcheniya ]]": "arenda-pomeshcheniya",
		"Ответ.\n[DOC:zaym]":                      "zaym", // single brackets: the model sometimes drops one
		"Ответ.\n[[doc:podryad]]":                 "podryad",
		"Ответ без документа.":                    "",
		"[[DOC:]]":                                "",
		"[[DOC:Bad Slug!]]":                       "",
	} {
		if got := DocMarker(in); got != want {
			t.Errorf("DocMarker(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestStripDocMarker(t *testing.T) {
	if got := StripDocMarker("Ответ по ст. 309 ГК РФ.\n\n[[DOC:pretenziya]]\n"); got != "Ответ по ст. 309 ГК РФ." {
		t.Fatalf("got %q", got)
	}
	if got := StripDocMarker("Сумма [в рублях] указана."); got != "Сумма [в рублях] указана." {
		t.Fatalf("ordinary brackets must stay: %q", got)
	}
}

// While streaming, the user sees the text without the marker; a tail that
// may still become a marker waits, ordinary brackets go out once they can't.
func TestChatVisibleHoldsPossibleMarker(t *testing.T) {
	cases := []struct{ full, want string }{
		{"Ответ.", "Ответ."},
		{"Ответ.\n[", "Ответ.\n"},
		{"Ответ.\n[[D", "Ответ.\n"},
		{"Ответ.\n[[DOC:pret", "Ответ.\n"},
		{"Ответ.\n[[DOC:pretenziya]]", "Ответ.\n"},
		{"Сумма [в", "Сумма [в"}, // cannot be a marker any more
		{"Сумма [в рублях] указана", "Сумма [в рублях] указана"},
		{"Ответ.\n[[DOC:pretenziya]]\n", "Ответ.\n\n"},
	}
	for _, c := range cases {
		if got := ChatVisible(c.full); got != c.want {
			t.Errorf("ChatVisible(%q) = %q, want %q", c.full, got, c.want)
		}
	}
}

// What was already shown never changes while the answer grows: deltas can
// be sent as the difference.
func TestChatVisibleIsPrefixStable(t *testing.T) {
	full := "Это задолженность по договору (ст. 309 ГК РФ). Сумма [без НДС] не важна.\n[[DOC:pretenziya]]"
	prev := ""
	for i := 1; i <= len(full); i++ {
		v := ChatVisible(full[:i])
		if len(v) < len(prev) || v[:len(prev)] != prev {
			t.Fatalf("at %d: %q is not a continuation of %q", i, v, prev)
		}
		prev = v
	}
	if prev != "Это задолженность по договору (ст. 309 ГК РФ). Сумма [без НДС] не важна.\n" {
		t.Fatalf("final = %q", prev)
	}
}

// An answer cut off by the token limit mid-marker must not show or save
// the half marker.
func TestStripDocMarkerDropsCutMarker(t *testing.T) {
	for _, in := range []string{"Ответ.\n[[DOC:pretenz", "Ответ.\n[[DO", "Ответ.\n["} {
		if got := StripDocMarker(in); got != "Ответ." {
			t.Errorf("StripDocMarker(%q) = %q", in, got)
		}
	}
}

// A marker always fits the held tail, so the shown text only grows.
func TestMarkerIsBounded(t *testing.T) {
	long := "[[DOC:" + strings.Repeat("a", 200) + "]]"
	if DocMarker("Ответ "+long) != "" {
		t.Fatal("an over-long slug must not count as a marker")
	}
	full := "Ответ.\n[[  DOC  :  arenda-pomeshcheniya  ]]"
	prev := ""
	for i := 1; i <= len(full); i++ {
		v := ChatVisible(full[:i])
		if len(v) < len(prev) || v[:len(prev)] != prev {
			t.Fatalf("at %d: %q does not continue %q", i, v, prev)
		}
		prev = v
	}
}
