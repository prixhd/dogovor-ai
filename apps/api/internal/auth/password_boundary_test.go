package auth

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// Boundary table for CheckPasswordPolicy: 8..128 characters, counted in
// runes (not bytes), so Cyrillic and emoji count one each.
func TestPasswordPolicyBoundaries(t *testing.T) {
	ascii := func(n int) string { return strings.Repeat("a", n) }
	cyr := func(n int) string { return strings.Repeat("ж", n) }   // 2 bytes a rune
	emoji := func(n int) string { return strings.Repeat("🔐", n) } // 4 bytes a rune
	cases := []struct {
		name string
		pw   string
		ok   bool
	}{
		{"empty", "", false},
		{"ascii 1", ascii(1), false},
		{"ascii 7 (min-1)", ascii(7), false},
		{"ascii 8 (min)", ascii(8), true},
		{"ascii 9 (min+1)", ascii(9), true},
		{"ascii 127 (max-1)", ascii(127), true},
		{"ascii 128 (max)", ascii(128), true},
		{"ascii 129 (max+1)", ascii(129), false},
		{"ascii 10000", ascii(10000), false},
		{"cyrillic 7 (14 bytes)", cyr(7), false},
		{"cyrillic 8", cyr(8), true},
		{"cyrillic 128 (256 bytes)", cyr(128), true},
		{"cyrillic 129", cyr(129), false},
		{"emoji 7 (28 bytes)", emoji(7), false},
		{"emoji 8", emoji(8), true},
		{"emoji 128 (512 bytes)", emoji(128), true},
		{"emoji 129", emoji(129), false},
		// A ZWJ family emoji is 7 runes although it looks like one character.
		{"one ZWJ family emoji + 1", "👨‍👩‍👧‍👦" + "a", true},
		// NIST 800-63B: no composition rules, spaces are allowed.
		{"8 spaces", strings.Repeat(" ", 8), true},
		{"spaces around 6 letters", " abcdef ", true},
		{"html", "<script>", true},
		// Invalid UTF-8: each bad byte counts as one rune (U+FFFD).
		{"8 invalid bytes", strings.Repeat("\xff", 8), true},
		{"NUL bytes", strings.Repeat("\x00", 8), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			err := CheckPasswordPolicy(c.pw)
			if (err == nil) != c.ok {
				t.Fatalf("CheckPasswordPolicy(%d runes, %d bytes) = %v, want ok=%v", utf8.RuneCountInString(c.pw), len(c.pw), err, c.ok)
			}
			if err != nil && !strings.Contains(err.Error(), "пароль") {
				t.Fatalf("message must be Russian and name the password: %q", err)
			}
		})
	}
}

// The longest allowed password still hashes and verifies; one rune off fails.
func TestPasswordMaxLengthRoundTrip(t *testing.T) {
	pw := strings.Repeat("🔐", 128)
	h, err := HashPassword(pw)
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword(h, pw) {
		t.Fatal("max-length password rejected")
	}
	if VerifyPassword(h, strings.Repeat("🔐", 127)) {
		t.Fatal("a prefix verified")
	}
}
