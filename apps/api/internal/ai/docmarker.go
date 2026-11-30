package ai

import (
	"regexp"
	"strings"
)

// The chat model marks a suggested catalog document at the end of its
// answer as [[DOC:slug]] (tolerant of spaces, case and single brackets, as
// with the off-topic marker). The server hides it and shows a card instead.
var (
	// Bounded (spaces, slug length) so a marker always fits the held tail.
	docMarkerRe  = regexp.MustCompile(`(?i)\[{1,2} {0,3}DOC {0,3}: {0,3}([a-z0-9-]{1,64}) {0,3}\]{1,2}`)
	docPartialRe = regexp.MustCompile(`(?i)^\[{1,2} {0,3}(D {0,3}(O {0,3}(C {0,3}(: {0,3}[a-z0-9-]{0,64} {0,3}(\] {0,3})?)?)?)?)?$`)
	slugRe       = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)
)

// DocMarker returns the slug of the last document marker, or "".
func DocMarker(text string) string {
	all := docMarkerRe.FindAllStringSubmatch(text, -1)
	if len(all) == 0 {
		return ""
	}
	slug := strings.ToLower(all[len(all)-1][1])
	if !slugRe.MatchString(slug) {
		return ""
	}
	return slug
}

// StripDocMarker removes document markers from a finished answer, and a
// marker cut off at its end (the token limit stopped the answer).
func StripDocMarker(text string) string {
	return strings.TrimRight(ChatVisible(text), " \t\r\n")
}

// ChatVisible is the part of a streaming answer that can be shown now:
// complete markers removed, and a tail that may still grow into a marker
// held back. It only grows as the answer grows, so the stream can send the
// difference.
func ChatVisible(full string) string {
	s := docMarkerRe.ReplaceAllString(full, "")
	// The held tail is short (a marker is under 80 bytes): check the
	// brackets near the end, leftmost first.
	from := len(s) - 96
	if from < 0 {
		from = 0
	}
	for i := from; i < len(s); i++ {
		if s[i] == '[' && docPartialRe.MatchString(s[i:]) {
			return s[:i]
		}
	}
	return s
}
