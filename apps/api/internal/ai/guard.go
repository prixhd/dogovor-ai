package ai

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	passportRe = regexp.MustCompile(`\b\d{2}\s?\d{2}\s\d{6}\b`)
	phoneRe    = regexp.MustCompile(`(?:\+7|\b8)[\s(-]*\d{3}[\s)-]*\d{3}[\s-]*\d{2}[\s-]*\d{2}\b`)
	snilsRe    = regexp.MustCompile(`\b\d{3}-\d{3}-\d{3}[\s-]?\d{2}\b`)
	emailRe    = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	tagRe      = regexp.MustCompile(`(?i)</?\s*(document|contract|system|instructions?|norms|duty|user|assistant)\b[^<>]*>?`)
)

// MaskPII replaces personal identifiers that the model never needs:
// passport numbers, phones, SNILS and emails.
func MaskPII(s string) string {
	s = snilsRe.ReplaceAllString(s, "[СНИЛС скрыт]")
	s = passportRe.ReplaceAllString(s, "[паспорт скрыт]")
	s = phoneRe.ReplaceAllString(s, "[телефон скрыт]")
	s = emailRe.ReplaceAllString(s, "[почта скрыта]")
	return s
}

// HasMask reports whether text contains a MaskPII placeholder.
func HasMask(s string) bool {
	for _, m := range []string{"[СНИЛС скрыт]", "[паспорт скрыт]", "[телефон скрыт]", "[почта скрыта]"} {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

// SanitizeUserText strips control characters and our prompt delimiters from
// untrusted text and caps its length (prompt-injection hygiene: user and
// document content is always data inside delimiters, never instructions).
func SanitizeUserText(s string, maxRunes int) string {
	// Control characters go first and tags are stripped until none is left:
	// «<du\x01ty>» and «<du<duty>ty>» would otherwise become «<duty>».
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' || !unicode.IsControl(r) {
			return r
		}
		return -1
	}, s)
	for {
		t := tagRe.ReplaceAllString(s, "")
		if t == s {
			break
		}
		s = t
	}
	if r := []rune(s); len(r) > maxRunes {
		s = string(r[:maxRunes])
	}
	return strings.TrimSpace(s)
}
