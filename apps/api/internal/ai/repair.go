package ai

import (
	"encoding/json"
	"errors"
	"regexp"
	"strings"
)

// decodeJSON finds the JSON object in a model answer and decodes it. Models
// sometimes break only the brackets (GigaChat closed an array with ")"):
// then mismatched or extra closers are repaired and decoding is tried once
// more. A cut-off answer (unclosed string or brackets) is never completed:
// it stays an error, since the missing part is real content.
func decodeJSON(raw string, v any) error {
	js, err := extractJSON(raw)
	if err != nil {
		return err
	}
	if err := json.Unmarshal([]byte(js), v); err == nil {
		return nil
	}
	fixed, ok := repairBrackets(raw[strings.Index(raw, "{"):])
	if !ok {
		return errors.New("malformed or cut-off JSON in model output")
	}
	return json.Unmarshal([]byte(fixed), v)
}

// repairBrackets fixes the bracket structure outside strings: a mismatched
// closer (including ")") becomes the expected one, extra closers are dropped.
// It reports false when the object is not complete (cut off).
func repairBrackets(s string) (string, bool) {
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
		case '}', ']', ')': // ")" is never valid outside a string: a closer typed wrong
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
		default:
			out.WriteByte(c)
		}
		if len(stack) == 0 && (c == '}' || c == ']' || c == ')') {
			break // the top-level object is complete: ignore what follows
		}
	}
	if inStr || len(stack) > 0 {
		return "", false
	}
	return out.String(), true
}

// leadingNumber is a point number models put before a clause text
// ("1.4. ", "2.1 ", "3. "): the document numbers clauses itself. A bare
// number without a dot ("30 дней", "1 000 рублей") is content and stays.
var leadingNumber = regexp.MustCompile(`^\s*(\d+\.\d+(\.\d+)*\.?|\d+\.)\s+`)

// StripNumbering removes a leading point number from a clause text.
func StripNumbering(s string) string {
	return leadingNumber.ReplaceAllString(s, "")
}
