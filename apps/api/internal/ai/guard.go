package ai

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

var (
	passportRe = regexp.MustCompile(`\b\d{2}\s?\d{2}\s\d{6}\b`)
	// Passport written without a space or as "серия … номер …": only after a
	// label, because a bare 10-digit number is indistinguishable from an INN.
	passportCtxRe = regexp.MustCompile(`(?i)(?:паспорт\p{L}*|сери[яиюе])[^\d]{0,20}(\d{2}\s?\d{2}(?:\d{6}|[^\d]{1,12}\d{6}))`)
	phoneRe       = regexp.MustCompile(`(?:\+7|\b8)[\s(-]*\d{3}[\s)-]*\d{3}[\s-]*\d{2}[\s-]*\d{2}\b`)
	// Phone written with a leading 7 and no plus; the area code starts with 3, 4, 8 or 9.
	phone7Re = regexp.MustCompile(`\b7[\s(-]*[3489]\d{2}[\s)-]*\d{3}[\s-]*\d{2}[\s-]*\d{2}\b`)
	snilsRe  = regexp.MustCompile(`\b\d{3}-\d{3}-\d{3}[\s-]?\d{2}\b`)
	emailRe  = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)
	tagRe    = regexp.MustCompile(`(?i)</?\s*(document|contract|system|instructions?|norms|duty|user|assistant)\b[^<>]*>?`)

	// BIK counts only right after the label: a bare 9-digit number is too common.
	bikRe = regexp.MustCompile(`(?i)БИК[^\d]{0,15}(04\d{7})`)
	// Card grouped by 4 (optionally a short last group for 19-digit cards).
	cardSpacedRe = regexp.MustCompile(`\d{4}(?:[ -]\d{4}){3}[ -]\d{1,3}|\d{4}(?:[ -]\d{4}){3}`)
	account20Re  = regexp.MustCompile(`\d{20}`)
	innRe        = regexp.MustCompile(`\d{10,12}`)
	moneyLabel   = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{N}_])(?:сумма|цена|стоимость|оплата|аванс|возврат|плат[её]ж|лимит[ \t]+ответственности)[ \t:=—-]+$`)
	rubleSuffix  = regexp.MustCompile(`(?i)^(?:[,.]\d{1,2})?[ \t]*(?:₽|руб\.|рублей|рубля|рубль)(?:$|[^\p{L}\p{N}_])`)
	ogrnCardRe   = regexp.MustCompile(`\d{13,19}`)
	snils11Re    = regexp.MustCompile(`\d{11}`)
)

func isDigit(b byte) bool { return b >= '0' && b <= '9' }

// maskSpans replaces group grp of every match of re that sits on digit
// boundaries (no digit right before or after) and passes ok, which gets the
// digits only. A nil ok accepts everything.
func maskSpans(s string, re *regexp.Regexp, grp int, ok func(d string) bool, ph string) string {
	return maskMatchingSpans(s, re, grp, ph, func(from, to int) bool {
		return ok == nil || ok(onlyDigits(s[from:to]))
	})
}

func maskMatchingSpans(s string, re *regexp.Regexp, grp int, ph string, match func(from, to int) bool) string {
	idx := re.FindAllStringSubmatchIndex(s, -1)
	if len(idx) == 0 {
		return s
	}
	var b strings.Builder
	last := 0
	for _, m := range idx {
		from, to := m[2*grp], m[2*grp+1]
		if from < last {
			continue
		}
		if from > 0 && isDigit(s[from-1]) || to < len(s) && isDigit(s[to]) {
			continue
		}
		if !match(from, to) {
			continue
		}
		b.WriteString(s[last:from])
		b.WriteString(ph)
		last = to
	}
	b.WriteString(s[last:])
	return b.String()
}

func onlyDigits(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if isDigit(s[i]) {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func weighted(d string, w []int) int {
	sum := 0
	for i, c := range w {
		sum += c * int(d[i]-'0')
	}
	return sum
}

// validINN checks the control digits of a 10-digit (legal entity) or
// 12-digit (person) Russian INN.
func validINN(d string) bool {
	switch len(d) {
	case 10:
		return weighted(d, []int{2, 4, 10, 3, 5, 9, 4, 6, 8})%11%10 == int(d[9]-'0')
	case 12:
		return weighted(d, []int{7, 2, 4, 10, 3, 5, 9, 4, 6, 8})%11%10 == int(d[10]-'0') &&
			weighted(d, []int{3, 7, 2, 4, 10, 3, 5, 9, 4, 6, 8})%11%10 == int(d[11]-'0')
	}
	return false
}

// validOGRN checks a 13-digit OGRN (mod 11) or a 15-digit OGRNIP (mod 13).
func validOGRN(d string) bool {
	var mod int64
	switch len(d) {
	case 13:
		mod = 11
	case 15:
		mod = 13
	default:
		return false
	}
	n, err := strconv.ParseInt(d[:len(d)-1], 10, 64)
	return err == nil && int(n%mod%10) == int(d[len(d)-1]-'0')
}

func validLuhn(d string) bool {
	if len(d) < 13 || len(d) > 19 {
		return false
	}
	sum := 0
	for i := 0; i < len(d); i++ {
		v := int(d[len(d)-1-i] - '0')
		if i%2 == 1 {
			if v *= 2; v > 9 {
				v -= 9
			}
		}
		sum += v
	}
	return sum%10 == 0
}

func validSNILS(d string) bool {
	if len(d) != 11 {
		return false
	}
	sum := 0
	for i := 0; i < 9; i++ {
		sum += (9 - i) * int(d[i]-'0')
	}
	if sum > 101 {
		sum %= 101
	}
	if sum >= 100 {
		sum = 0
	}
	return sum == int(d[9]-'0')*10+int(d[10]-'0')
}

// maskPhone7 masks "7 999 …" phones but skips ones that continue a longer
// number ("1 7 999 …").
func maskPhone7(s string) string {
	var b strings.Builder
	last := 0
	for _, m := range phone7Re.FindAllStringIndex(s, -1) {
		if m[0] >= 2 && s[m[0]-1] == ' ' && isDigit(s[m[0]-2]) {
			continue
		}
		b.WriteString(s[last:m[0]])
		b.WriteString("[телефон скрыт]")
		last = m[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// MaskPII replaces personal and bank identifiers that the model never needs:
// passports, phones, SNILS, emails, INN, OGRN, bank accounts, BIK and cards.
// Numeric identifiers are matched on digit boundaries and, where a checksum
// exists (INN, OGRN, SNILS, cards), masked only when it is valid. Order
// matters: longer and more specific patterns go first, so a 20-digit account
// is never masked piecemeal as an INN. Names and addresses are NOT masked.
func MaskPII(s string) string {
	return maskPII(s, false)
}

func maskPII(s string, keepMoney bool) string {
	s = snilsRe.ReplaceAllString(s, "[СНИЛС скрыт]")
	s = maskSpans(s, account20Re, 0, nil, "[счёт скрыт]")
	s = maskSpans(s, bikRe, 1, nil, "[БИК скрыт]")
	s = maskSpans(s, ogrnCardRe, 0, validOGRN, "[ОГРН скрыт]")
	s = maskSpans(s, cardSpacedRe, 0, validLuhn, "[карта скрыта]")
	s = maskSpans(s, ogrnCardRe, 0, validLuhn, "[карта скрыта]")
	s = passportRe.ReplaceAllString(s, "[паспорт скрыт]")
	s = maskSpans(s, passportCtxRe, 1, nil, "[паспорт скрыт]")
	s = maskMatchingSpans(s, innRe, 0, "[ИНН скрыт]", func(from, to int) bool {
		if !validINN(s[from:to]) {
			return false
		}
		// In contract prompts, require both a monetary label and currency.
		// An explicit INN and unlabelled numbers still use the checksum.
		return !keepMoney || !rubleSuffix.MatchString(s[to:]) || !moneyLabel.MatchString(s[:from])
	})
	s = phoneRe.ReplaceAllString(s, "[телефон скрыт]")
	s = maskPhone7(s)
	s = maskSpans(s, snils11Re, 0, validSNILS, "[СНИЛС скрыт]")
	s = emailRe.ReplaceAllString(s, "[почта скрыта]")
	return s
}

var maskPlaceholders = []string{
	"[СНИЛС скрыт]", "[паспорт скрыт]", "[телефон скрыт]", "[почта скрыта]",
	"[ИНН скрыт]", "[ОГРН скрыт]", "[счёт скрыт]", "[БИК скрыт]", "[карта скрыта]",
	"[скрыто]", "[организация скрыта]", "[имя скрыто]", "[адрес скрыт]", "[дата рождения скрыта]",
}

// HasMask reports whether text contains a MaskPII placeholder.
func HasMask(s string) bool {
	s = strings.ToLower(s)
	for _, m := range maskPlaceholders {
		if strings.Contains(s, strings.ToLower(m)) {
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

// LocalIDs finds company and bank identifiers in the original text: «inn»,
// «ogrn», «bik» and «account» (a settlement account, 40…; correspondent
// accounts 301… are left out). The server fills these fields itself, so the
// model only ever sees their MaskPII placeholders (audit 09.12). Each kind
// lists distinct values in order of appearance.
func LocalIDs(s string) map[string][]string {
	out := map[string][]string{}
	add := func(kind, v string) {
		for _, x := range out[kind] {
			if x == v {
				return
			}
		}
		out[kind] = append(out[kind], v)
	}
	each := func(re *regexp.Regexp, grp int, f func(d string)) {
		for _, m := range re.FindAllStringSubmatchIndex(s, -1) {
			from, to := m[2*grp], m[2*grp+1]
			if from > 0 && isDigit(s[from-1]) || to < len(s) && isDigit(s[to]) {
				continue
			}
			f(s[from:to])
		}
	}
	each(account20Re, 0, func(d string) {
		if strings.HasPrefix(d, "40") {
			add("account", d)
		}
	})
	each(bikRe, 1, func(d string) { add("bik", d) })
	each(ogrnCardRe, 0, func(d string) {
		if validOGRN(d) {
			add("ogrn", d)
		}
	})
	each(innRe, 0, func(d string) {
		if validINN(d) {
			add("inn", d)
		}
	})
	return out
}
