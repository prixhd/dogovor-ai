package ai

import (
	"strings"
	"testing"
)

func TestPrepareUserTextMasksBeforeLimiting(t *testing.T) {
	const prefix = "Договор: "
	got := PrepareUserText(prefix+"паспорт 45\u00a010\u202f123456", len([]rune(prefix))+16)
	if strings.Contains(got, "45") || strings.Contains(got, "123") {
		t.Fatal("a partial passport survived the text limit")
	}
}

func TestPrepareUserTextKeepsContractTerms(t *testing.T) {
	const input = "Иванов Иван Иванович, ул. Садовая, д. 4; паспорт AB 1234567; +44 7700 900123; оплата 150 000 руб. в течение 10 дней."
	got := PrepareUserText(input, 0)
	for _, private := range []string{"Иванов", "Садовая", "1234567", "7700"} {
		if strings.Contains(got, private) {
			t.Errorf("found %q in prepared text %q", private, got)
		}
	}
	if !strings.Contains(got, "оплата 150 000 руб. в течение 10 дней.") {
		t.Fatalf("contract terms changed: %q", got)
	}
}

func TestAddressMaskPreservesAdjacentTerms(t *testing.T) {
	for _, address := range []string{
		"Тестоград, Набережная 77",
		"г. Москва, ул. Садовая, д. 4, кв. 8",
		"улица Лесная, дом 7",
		"пр-т Мира, д. 12/3",
		"наб. Речная, д. 5",
		"ул. садовая, д. 4",
		"ул. 8 Марта, д. 5",
	} {
		t.Run(address, func(t *testing.T) {
			terms := "комиссия 7 процентов, оплата 283 740 рублей, срок 27 января 2027 года."
			got := PrepareUserText("Стороны согласовали: адрес: "+address+", "+terms, 0)
			if strings.Contains(got, address) || !strings.Contains(got, "[адрес скрыт]") {
				t.Fatalf("address survived: %q", got)
			}
			if !strings.HasSuffix(got, terms) {
				t.Fatalf("adjacent terms were changed: %q", got)
			}
		})
	}
}

func TestPrivacyMasksObservedFreeTextValues(t *testing.T) {
	input := "Макет Рукописин живёт в Тестоград, Набережная 77. Дата рождения 19.04.1983. Вернуть сумму 27.01.2027, комиссия 7 процентов."
	got := PrepareUserText(input, 0)
	for _, value := range []string{"Макет", "Рукописин", "Тестоград", "Набережная", "19.04.1983"} {
		if strings.Contains(got, value) {
			t.Errorf("private fragment %q survived: %q", value, got)
		}
	}
	if !strings.HasSuffix(got, "Вернуть сумму 27.01.2027, комиссия 7 процентов.") {
		t.Fatalf("contract terms changed: %q", got)
	}
}

func TestPrivacyPreservesAddressInstructions(t *testing.T) {
	for _, text := range []string{
		"Адрес: согласовать позднее, комиссия 7 процентов.",
		"По адресу: указанному в приложении, оплата 150 000 рублей.",
		"Договор Займа. Возврат Суммы. Согласование Сроков. Дата договора 19.04.1983.",
		"Гражданский Кодекс. Банк России.",
		"Москва, Комиссия 7 процентов, срок 15 дней.",
		"Москва, Оплата 150000 рублей, срок 15 дней.",
	} {
		if got := PrepareUserText(text, 0); got != text {
			t.Errorf("ordinary contract text changed: %q => %q", text, got)
		}
	}
}

func TestPrivacyReplacesOrganizationName(t *testing.T) {
	text := "Гражданский Кодекс. ООО «Александр Петров». Банк России."
	got := PrepareUserText(text, 0)
	if strings.Contains(got, "Александр Петров") || !strings.Contains(got, "[организация скрыта]") || !strings.Contains(got, "Банк России") {
		t.Fatalf("organization policy: %s", got)
	}
}

func TestPrivacyDatesAndAddressBoundaries(t *testing.T) {
	tests := []struct {
		text string
		hide []string
		keep string
	}{
		{"Дата рождения: 19 апреля 1983 года, срок возврата 19 апреля 2027 года.", []string{"19 апреля 1983"}, "срок возврата 19 апреля 2027 года."},
		{"DOB: 1983-04-19, payment due 2027-01-27.", []string{"1983-04-19"}, "payment due 2027-01-27."},
		{"Иван Петров проживает в г. Москва, ул. Садовая, д. 4, кв. 8, цена 10 000 рублей.", []string{"Иван Петров", "Москва", "Садовая", "кв. 8"}, "цена 10 000 рублей."},
		{"Адрес: ул. Садовая, д. 4; неустойка 0,1% за каждый день.", []string{"Садовая"}, "неустойка 0,1% за каждый день."},
		{"Адрес: Тестоград, Набережная 77. Срок передачи 15 дней.", []string{"Тестоград", "Набережная"}, "Срок передачи 15 дней."},
		{"Иван Петров родился 19.04.1983. Оплата до 19.04.2027.", []string{"Иван", "Петров", "19.04.1983"}, "Оплата до 19.04.2027."},
		{"ЗАЕМЩИК: Черновиков Листомир, 14 марта 1988 г.р.; цена 150 000 рублей.", []string{"Черновиков", "Листомир", "14 марта 1988"}, "цена 150 000 рублей."},
		{"Адрес: микрорайон Янтарных Макетов, д. 17/2, корп. 4, кв. 21, срок 15 дней.", []string{"Янтарных", "17/2", "корп. 4", "кв. 21"}, "срок 15 дней."},
	}
	for _, tt := range tests {
		got := PrepareUserText(tt.text, 0)
		for _, value := range tt.hide {
			if strings.Contains(got, value) {
				t.Errorf("private fragment %q survived: %q", value, got)
			}
		}
		if !strings.HasSuffix(got, tt.keep) {
			t.Errorf("contract terms lost: %q", got)
		}
	}
	if !HasMask("[дата рождения скрыта]") {
		t.Fatal("date marker must prevent automatic document rewrites")
	}
}

func TestPrivacyKeepsMoneyWithINNChecksum(t *testing.T) {
	const input = "Лимит ответственности 1500000000 рублей; ИНН 1500000000; код 1500000000."
	const want = "Лимит ответственности 1500000000 рублей; ИНН [ИНН скрыт]; код [ИНН скрыт]."
	if got := PrepareUserText(input, 0); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if strings.Contains(MaskPII(input), "1500000000") {
		t.Error("general-purpose identifier masking changed")
	}
}
