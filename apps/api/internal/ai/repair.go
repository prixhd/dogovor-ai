package ai

import (
	"encoding/json"
	"regexp"
	"strings"
)

// decodeJSON finds the JSON object in a model answer and decodes it. Models
// sometimes break only the brackets (GigaChat closed an array with ")"):
// then the brackets are repaired and decoding is tried once more. The result
// still goes through the same strict validation as any answer.
func decodeJSON(raw string, v any) error {
	js, err := extractJSON(raw)
	if err != nil {
		// A missing final "}" leaves no closing brace to find.
		i := strings.Index(raw, "{")
		if i < 0 {
			return err
		}
		js = raw[i:]
	}
	if err := json.Unmarshal([]byte(js), v); err == nil {
		return nil
	}
	return json.Unmarshal([]byte(repairBrackets(strings.TrimRight(raw[strings.Index(raw, "{"):], " \n\t`"))), v)
}

// repairBrackets fixes the bracket structure outside strings: drops ")",
// turns a mismatched closer into the expected one, drops extra closers and
// appends the missing ones (closing an unterminated string first).
func repairBrackets(s string) string {
	var out strings.Builder
	var stack []byte
	inStr, esc := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if inStr {
			out.WriteByte(c)
			switch {
			case esc:
				esc = false
			case c == '\\':
				esc = true
			case c == '"':
				inStr = false
			}
			continue
		}
		switch c {
		case '"':
			inStr = true
			out.WriteByte(c)
		case '{', '[':
			stack = append(stack, c)
			out.WriteByte(c)
		case '}', ']':
			if len(stack) == 0 {
				continue // a closer with nothing open
			}
			top := stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			if top == '{' {
				out.WriteByte('}')
			} else {
				out.WriteByte(']')
			}
		case ')':
			// never valid outside a string
		default:
			out.WriteByte(c)
		}
		if len(stack) == 0 && (c == '}' || c == ']') {
			break // the top-level object is complete: ignore what follows
		}
	}
	if inStr {
		out.WriteByte('"')
	}
	for i := len(stack) - 1; i >= 0; i-- {
		if stack[i] == '{' {
			out.WriteByte('}')
		} else {
			out.WriteByte(']')
		}
	}
	return out.String()
}

// leadingNumber is a point number models put before a clause text
// ("1.4. ", "2.1 "): the document numbers clauses itself.
var leadingNumber = regexp.MustCompile(`^\s*\d+(\.\d+)*\.?\s+`)

// StripNumbering removes a leading point number from a clause text.
func StripNumbering(s string) string {
	return leadingNumber.ReplaceAllString(s, "")
}
