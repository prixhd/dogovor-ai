package tmpl

import (
	"strings"
	"testing"
)

func fptr(f float64) *float64 { return &f }

// The questionnaire's textarea allows 5000 characters in the browser; the
// server must count the same characters (runes), not UTF-8 bytes, or a
// Cyrillic text of 2501+ letters is refused as «too long».
func TestCheckValueLengthCountsRunes(t *testing.T) {
	f := Field{ID: "terms", Type: TypeTextarea}
	cases := []struct {
		name string
		v    string
		ok   bool
	}{
		{"ascii 5000 (max)", strings.Repeat("a", 5000), true},
		{"ascii 5001 (max+1)", strings.Repeat("a", 5001), false},
		{"cyrillic 2501 (5002 bytes)", strings.Repeat("ж", 2501), true},
		{"cyrillic 4999 (max-1)", strings.Repeat("ж", 4999), true},
		{"cyrillic 5000 (max)", strings.Repeat("ж", 5000), true},
		{"cyrillic 5001 (max+1)", strings.Repeat("ж", 5001), false},
		{"emoji 5000 (20000 bytes)", strings.Repeat("😀", 5000), true},
		{"emoji 5001", strings.Repeat("😀", 5001), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			msg := checkValue(f, c.v)
			if (msg == "") != c.ok {
				t.Fatalf("checkValue = %q, want ok=%v", msg, c.ok)
			}
		})
	}
}

// Number and money: min/max edges from the template, negatives, junk.
func TestCheckValueNumberBoundaries(t *testing.T) {
	f := Field{ID: "days", Type: TypeNumber, Min: fptr(1), Max: fptr(30)}
	cases := []struct {
		v  string
		ok bool
	}{
		{"0", false}, {"1", true}, {"2", true}, {"29", true}, {"30", true}, {"31", false},
		{"1,5", true}, {"30.0001", false}, {" 15 ", true}, {"1 0", true}, // spaces are group separators
		{"abc", false}, {"NaN", false}, {"Inf", false}, {"-1", false},
		{"1e1", true}, // ParseFloat reads exponents; the browser field strips letters first
	}
	for _, c := range cases {
		if msg := checkValue(f, c.v); (msg == "") != c.ok {
			t.Errorf("number %q: %q, want ok=%v", c.v, msg, c.ok)
		}
	}
	money := Field{ID: "price", Type: TypeMoney}
	for _, c := range []struct {
		v  string
		ok bool
	}{{"0", true}, {"0,01", true}, {"-0,01", false}, {"1 000 000,50", true}, {"1\u00a0000", true}, {"1\u202f000", true}, {"1\t000", false}} {
		if msg := checkValue(money, c.v); (msg == "") != c.ok {
			t.Errorf("money %q: %q, want ok=%v", c.v, msg, c.ok)
		}
	}
}

func TestCheckValueFormats(t *testing.T) {
	cases := []struct {
		f  Field
		v  string
		ok bool
	}{
		{Field{Type: TypeDate}, "2024-02-29", true},
		{Field{Type: TypeDate}, "2023-02-29", false},
		{Field{Type: TypeDate}, "29.02.2024", false},
		{Field{Type: TypeDate}, "2024-13-01", false},
		{Field{Type: TypeAccount}, strings.Repeat("4", 19), false},
		{Field{Type: TypeAccount}, strings.Repeat("4", 20), true},
		{Field{Type: TypeAccount}, strings.Repeat("4", 21), false},
		{Field{Type: TypeSelect, Options: []Option{{Value: "a"}}}, "a", true},
		{Field{Type: TypeSelect, Options: []Option{{Value: "a"}}}, "A", false},
		{Field{Type: TypeSelect, Options: []Option{{Value: "a"}}}, "<script>", false},
		{Field{Type: TypeText}, "<b>жирный</b> 👍", true}, // stored as text, escaped on render
	}
	for _, c := range cases {
		if msg := checkValue(c.f, c.v); (msg == "") != c.ok {
			t.Errorf("%s %q: %q, want ok=%v", c.f.Type, c.v, msg, c.ok)
		}
	}
}
