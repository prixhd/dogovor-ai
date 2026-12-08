package ai

import (
	"strings"
	"testing"
)

func TestMaskPIIForms(t *testing.T) {
	cases := []struct{ name, in, want string }{
		// existing behaviour
		{"passport spaced", "паспорт 45 10 123456 выдан", "паспорт [паспорт скрыт] выдан"},
		{"phone +7", "тел. +7 (999) 123-45-67.", "тел. [телефон скрыт]."},
		{"phone 8", "8 999 123 45 67", "[телефон скрыт]"},
		{"snils dashed", "СНИЛС 112-233-445 95", "СНИЛС [СНИЛС скрыт]"},
		{"email", "a.b@mail.ru", "[почта скрыта]"},
		// INN
		{"inn 10", "ИНН 7707083893,", "ИНН [ИНН скрыт],"},
		{"inn 12", "ИНН 500100732259 ", "ИНН [ИНН скрыт] "},
		// OGRN / OGRNIP
		{"ogrn", "ОГРН 1027700132195.", "ОГРН [ОГРН скрыт]."},
		{"ogrnip", "ОГРНИП 304500116000157", "ОГРНИП [ОГРН скрыт]"},
		// account
		{"account", "р/с 40702810400000123456 в банке", "р/с [счёт скрыт] в банке"},
		// BIK
		{"bik", "БИК 044525225", "БИК [БИК скрыт]"},
		{"bik lower", "бик: 044525225;", "бик: [БИК скрыт];"},
		// cards
		{"card plain", "карта 4111111111111111", "карта [карта скрыта]"},
		{"card spaced", "карта 4111 1111 1111 1111.", "карта [карта скрыта]."},
		{"card dashed", "4111-1111-1111-1111", "[карта скрыта]"},
		// passport without space / series-number
		{"passport plain", "Паспорт: 4510123456", "Паспорт: [паспорт скрыт]"},
		{"passport serial", "серия 4510 номер 123456", "серия [паспорт скрыт]"},
		{"passport serial 2", "Серия 45 10 № 123456", "Серия [паспорт скрыт]"},
		// SNILS plain
		{"snils plain", "СНИЛС 11223344595", "СНИЛС [СНИЛС скрыт]"},
		// phone without plus
		{"phone 7 spaced", "тел 7 999 123-45-67", "тел [телефон скрыт]"},
		{"phone 7 parens", "тел 7(999)1234567", "тел [телефон скрыт]"},
		// a 20-digit account must not be partly masked as INN/OGRN/card
		{"account whole", "40702810400000123456", "[счёт скрыт]"},
	}
	for _, c := range cases {
		if got := MaskPII(c.in); got != c.want {
			t.Errorf("%s: MaskPII(%q) = %q, want %q", c.name, c.in, got, c.want)
		}
	}
}

func TestMaskPIIKeepsOrdinaryNumbers(t *testing.T) {
	for _, in := range []string{
		"от 01.02.2024 до 31.12.2025",
		"сумма 1 500 000 руб.",
		"сумма 1500000001 руб.",
		"в силу ст. 395 ГК РФ и ст. 70 ТК РФ",
		"Договор № 12/2024 от 01.02.2024",
		"номер 1234567890 без контекста",
		"код 123456789012",
		"БИК банка указан в приложении, 044525225",
		"4111 1111 1111 1112", // fails Luhn
		"13 12 2024 7 500 000",
		"цена 7 500 000 12 34",
		"в 1 7 999 123 45 67", // mid-number, not a phone start
	} {
		if got := MaskPII(in); got != in {
			t.Errorf("false positive: MaskPII(%q) = %q", in, got)
		}
	}
}

func TestHasMaskKnowsEveryPlaceholder(t *testing.T) {
	for _, p := range []string{"[СНИЛС скрыт]", "[паспорт скрыт]", "[телефон скрыт]", "[почта скрыта]",
		"[ИНН скрыт]", "[ОГРН скрыт]", "[счёт скрыт]", "[БИК скрыт]", "[карта скрыта]"} {
		if !HasMask("текст " + p) {
			t.Errorf("HasMask misses %q", p)
		}
	}
	if HasMask("обычный текст") {
		t.Error("false positive")
	}
}

func TestLocalIDs(t *testing.T) {
	text := "ООО «Ромашка», ИНН 7707083893, ОГРН 1027700132195, р/с 40702810938000012345, к/с 30101810400000000225, БИК 044525225. ИНН 7707083893 повторно."
	got := LocalIDs(text)
	want := map[string][]string{
		"inn":     {"7707083893"},
		"ogrn":    {"1027700132195"},
		"bik":     {"044525225"},
		"account": {"40702810938000012345"},
	}
	for k, v := range want {
		if strings.Join(got[k], ",") != strings.Join(v, ",") {
			t.Errorf("%s: got %v, want %v", k, got[k], v)
		}
	}
	if m := MaskPII(text); strings.Contains(m, "7707083893") || strings.Contains(m, "40702810938000012345") {
		t.Errorf("identifiers reach the model: %s", m)
	}
}
