package ai

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

// Address matches end at a house/apartment component. A following comma
// may introduce a price or deadline and must not extend the private span.
const addressWord = `[А-ЯЁA-Z][а-яёa-z0-9-]{0,39}`
const houseNumber = `\d{1,6}(?:[А-ЯЁа-яёA-Za-z])?(?:[/\-]\d{1,5})?`
const cityPrefix = `(?:(?i:г\.|город)[ \t]+)?` + addressWord + `(?:[ \t]+` + addressWord + `){0,2},[ \t]*`
const addressSuffix = `(?:,?[ \t]+(?i:кв\.|квартира|корп\.|корпус|строение|стр\.)[ \t]*` + houseNumber + `){0,3}`
const streetName = `[\p{L}\p{N}][\p{L}\p{N}.-]{0,39}(?:[ \t]+[\p{L}\p{N}.-]{1,40}){0,3}`
const birthDateValue = `(?:\d{1,2}[./-]\d{1,2}[./-]\d{4}|\d{4}-\d{2}-\d{2}|\d{1,2}[ \t]+(?i:января|февраля|марта|апреля|мая|июня|июля|августа|сентября|октября|ноября|декабря)[ \t]+\d{4})`

var (
	// Match label/value pairs and Russian full names with a patronymic.
	// These rules cover common text, without claiming to identify every name.
	labelledName        = regexp.MustCompile(`(?i:(?:фио|фамилия и имя|имя)[ \t]*[:=][ \t]*)([\p{Lu}][\p{Ll}-]{1,39}(?:[ \t]+[\p{Lu}][\p{Ll}-]{1,39}){0,2})`)
	labelledSigner      = regexp.MustCompile(`(?i:(?:подписант[ \t]*:|(?:генеральный[ \t]+)?директор[ \t:]+)[ \t]*)([\p{Lu}][\p{Ll}-]{1,39}(?:[ \t]+[\p{Lu}](?:[\p{Ll}-]{1,39}|\.)){1,2})`)
	russianFullName     = regexp.MustCompile(`[А-ЯЁ][а-яё-]{1,39}[ \t]+[А-ЯЁ][а-яё-]{1,39}[ \t]+[А-ЯЁ][а-яё-]{1,34}(?:овича|евича|овной|евной|овне|евне|ович|евич|ич|овна|евна|ична|инична)`)
	streetAddress       = regexp.MustCompile(`(?:` + cityPrefix + `)?(?i:ул\.|улица|проспект|пр-т|переулок|пер\.|набережная|наб\.|шоссе|бульвар|бул\.|мкр\.|микрорайон)[ \t]+` + streetName + `,?[ \t]+(?i:д\.|дом)[ \t]*` + houseNumber + addressSuffix)
	shortAddress        = regexp.MustCompile(cityPrefix + addressWord + `(?:[ \t]+` + addressWord + `){0,2}[ \t]+` + houseNumber + addressSuffix)
	addressTerms        = regexp.MustCompile(`(?i)(?:^|[ \t,])(?:комиссия|ставка|цена|срок|оплата|сумма|платёж|платеж|неустойка|проценты|штраф)[ \t]+\d`)
	nameWithContext     = regexp.MustCompile(`([А-ЯЁ][а-яё-]{1,39}[ \t]+[А-ЯЁ][а-яё-]{1,39})([ \t]+(?i:живёт|живет|проживает|родился|родилась|зарегистрирован|зарегистрирована)(?:[ \t,.]|$))`)
	borrowerName        = regexp.MustCompile(`(^|[^\p{L}\p{N}_])((?i:за[её]мщик)[ \t]+(?:[:—-][ \t]*)?|(?i:за[её]мщик)[:—-][ \t]*)(?:[А-ЯЁ][а-яё-]{1,39}[ \t]+[А-ЯЁ][а-яё-]{1,39})([^\p{L}\p{N}_]|$)`)
	birthDate           = regexp.MustCompile(`(?i:(?:дата[ \t]+рождения|дата[ \t]+рожд\.|родился|родилась|рождён|рождена|date[ \t]+of[ \t]+birth|dob)[ \t:=-]*)` + birthDateValue)
	birthDateWithSuffix = regexp.MustCompile(`\b` + birthDateValue + `[ \t]+(?i:г\.[ \t]*р\.)`)
	foreignPassport     = regexp.MustCompile(`(?i:(?:паспорт\p{L}*|passport)[ \t:№#]*)([A-Z]{1,3}[ \t-]*\d{5,10})`)
	organizationQuoted  = regexp.MustCompile(`(?i:(?:ООО|АО|ПАО|НАО|ЗАО|ОАО|ИП))[ \t]+[«"„“][^»"“”\n]{1,160}[»"“”]`)
	organizationPlain   = regexp.MustCompile(`(?:ООО|АО|ПАО|НАО|ЗАО|ОАО|ИП)[ \t]+[А-ЯЁA-Z][а-яёa-zA-ZА-ЯЁ0-9-]{1,60}(?:[ \t]+[А-ЯЁA-Z][а-яёa-zA-ZА-ЯЁ-]{1,60}){0,2}`)
	internationalPhone  = regexp.MustCompile(`\+[1-9](?:[ ().-]*\d){8,14}\b`)
)

// NormalizePrivacyText handles separators produced when text is copied from
// documents. It leaves the original document and form data untouched.
func NormalizePrivacyText(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\u00a0', '\u2007', '\u202f', '\u2009':
			return ' '
		case '\u200b', '\u2060', '\ufeff', '\u00ad':
			return -1
		case '\u2010', '\u2011', '\u2012', '\u2013', '\u2212':
			return '-'
		}
		return r
	}, s)
}

// PrepareUserText cleans untrusted text and masks it before applying the
// prompt length limit, so an identifier cut at the limit is hidden first.
func PrepareUserText(s string, maxRunes int) string {
	s = NormalizePrivacyText(s)
	s = SanitizeUserText(s, utf8.RuneCountInString(s))
	s = maskPII(s, true)
	s = organizationQuoted.ReplaceAllString(s, "[организация скрыта]")
	s = organizationPlain.ReplaceAllString(s, "[организация скрыта]")
	s = foreignPassport.ReplaceAllString(s, "[паспорт скрыт]")
	s = internationalPhone.ReplaceAllString(s, "[телефон скрыт]")
	s = streetAddress.ReplaceAllString(s, "[адрес скрыт]")
	s = shortAddress.ReplaceAllStringFunc(s, func(address string) string {
		if addressTerms.MatchString(address) {
			return address
		}
		return "[адрес скрыт]"
	})
	s = labelledName.ReplaceAllString(s, "[имя скрыто]")
	s = labelledSigner.ReplaceAllString(s, "[имя скрыто]")
	s = russianFullName.ReplaceAllString(s, "[имя скрыто]")
	s = borrowerName.ReplaceAllString(s, "$1$2[имя скрыто]$3")
	s = nameWithContext.ReplaceAllString(s, "[имя скрыто]$2")
	s = birthDateWithSuffix.ReplaceAllString(s, "[дата рождения скрыта]")
	s = birthDate.ReplaceAllString(s, "[дата рождения скрыта]")
	return trimPreparedText(s, maxRunes)
}

func trimPreparedText(s string, maxRunes int) string {
	if maxRunes <= 0 {
		return s
	}
	r := []rune(s)
	if len(r) <= maxRunes {
		return s
	}
	s = string(r[:maxRunes])
	// A partial marker must not be offered as a value for a form field.
	if start := strings.LastIndexByte(s, '['); start > strings.LastIndexByte(s, ']') {
		s = s[:start]
	}
	return strings.TrimSpace(s)
}

// LocalPartyNames supplies unambiguous labelled names without sending
// their originals to a provider. Multiple parties leave the field manual.
func LocalPartyNames(text string) map[string]string {
	out := make(map[string]string)
	if found := reDir.FindAllStringSubmatch(text, 2); len(found) == 1 {
		out["signer_name"] = found[0][2]
	}
	if found := reName.FindAllStringSubmatch(text, 2); len(found) == 1 {
		out["name"] = found[0][1]
	}
	return out
}

// LocalRequisites never calls a model. Ambiguous values stay manual.
func LocalRequisites(text string) map[string]string {
	out := LocalPartyNames(text)
	for kind, values := range LocalIDs(text) {
		if len(values) == 1 {
			out[kind] = values[0]
		}
	}
	unique := func(kind string, values []string) {
		set := map[string]bool{}
		for _, v := range values {
			v = strings.TrimSpace(v)
			if v != "" {
				set[v] = true
			}
		}
		if len(set) == 1 {
			for v := range set {
				out[kind] = v
			}
		} else if len(set) > 1 {
			delete(out, kind)
		}
	}
	companies := organizationQuoted.FindAllString(text, -1)
	if len(companies) == 0 {
		companies = organizationPlain.FindAllString(text, -1)
	}
	if existing := out["name"]; existing != "" {
		companies = append(companies, existing)
	}
	unique("name", companies)
	unique("email", emailRe.FindAllString(text, -1))
	unique("phone", phoneRe.FindAllString(text, -1))
	addresses := streetAddress.FindAllString(text, -1)
	if len(addresses) == 0 {
		addresses = shortAddress.FindAllString(text, -1)
	}
	unique("address", addresses)
	var passports []string
	for _, m := range passportCtxRe.FindAllStringSubmatch(text, -1) {
		passports = append(passports, m[1])
	}
	unique("passport", passports)
	return out
}

var extractionLabel = regexp.MustCompile(`(?i)^(должность|основание|на основании)[ \t]*[:=][ \t]*(.+)$`)
var extractionTerms = regexp.MustCompile(`(?i)(?:^|[ \t,;])(?:сумма|цена|стоимость|срок|оплата|комиссия|проценты|неустойка|штраф)[ \t:=]`)

// ExtractionResidual keeps only explicitly labelled authority/position lines.
// Identities and unrelated clauses never need the extraction provider.
func ExtractionResidual(text string) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		m := extractionLabel.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		value := strings.SplitN(m[2], ";", 2)[0]
		if loc := extractionTerms.FindStringIndex(value); loc != nil {
			value = value[:loc[0]]
		}
		value = PrepareUserText(value, 250)
		if value != "" {
			lines = append(lines, m[1]+": "+value)
		}
	}
	return strings.Join(lines, "\n")
}
