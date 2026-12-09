package ai

import (
	"strings"
	"testing"
)

func TestObviouslyOffTopic(t *testing.T) {
	off := []string{
		"Напиши программу на Python, которая сортирует список",
		"напиши код на javascript для калькулятора",
		"Реши уравнение x^2 - 5x + 6 = 0",
		"Сколько будет 17*23?",
		"Реши задачу: поезд едет со скоростью 60 км/ч",
		"Вычисли интеграл от sin x",
		"Напиши стих про осень",
		"Дай рецепт борща",
		"Переведи на английский: доброе утро",
		"Расскажи анекдот",
		"Напиши SQL запрос для выборки пользователей",
		"Как написать функцию на Go?",
		"Напиши код на C++ для сортировки",
		"Нужна программа на C# с формой",
	}
	for _, q := range off {
		if !ObviouslyOffTopic(q) {
			t.Errorf("not caught: %q", q)
		}
	}
	on := []string{
		"Какой максимальный испытательный срок?",
		"Составь договор на разработку программы на Python",
		"Как посчитать неустойку по договору поставки?",
		"Можно ли уволить сотрудника на больничном?",
		"Нужно ли платить налог при продаже квартиры?",
		"Как рассчитать проценты по ст. 395 ГК РФ?",
		"Напиши пункт о сроке оплаты 10 дней",
		"Помоги с претензией к поставщику, он не привёз товар",
		"Арендатор задерживает оплату, что делать?",
		"Сделай условие в пользу исполнителя",
		"Привет",
		"150 000",
		"30",
		"01/12/2025",
		"Замени долю 1/3 на 1/2",
		"Сколько будет 0,1% от 500000 за 30 дней просрочки?",
		"Отменили поставку из-за погоды, это форс-мажор?",
		"Стихийное бедствие освобождает от ответственности по договору?",
		"Можно ли продать по рецепту на лекарство без печати?",
		"Можно ли запатентовать алгоритм на Rust?",
		"Реши пример: пени за коммунальные услуги за 40 дней",
		"Посчитай капитальный ремонт по формуле, решите уравнение",
		"Сломался телефон, решить задачу с гарантией",
	}
	for _, q := range on {
		if ObviouslyOffTopic(q) {
			t.Errorf("legal question refused: %q", q)
		}
	}
}

func TestOffTopicMarker(t *testing.T) {
	for in, want := range map[string]bool{
		"[[OFFTOPIC]]":               true,
		"  [[OFFTOPIC]]\n":           true,
		"[[offtopic]]":               true,
		"[[OFFTOPIC]] Извините":      true,
		"[OFFTOPIC]":                 true,
		"**OFFTOPIC**":               true,
		"OFFTOPIC":                   true,
		"[1] Сначала договор":        false,
		"Ответ":                      false, // Cyrillic О, not the Latin marker
		"OFF-TOPIC":                  true,
		"OFF\u200bTOPIC":             true,
		"Часть ответа. [[OFFTOPIC]]": true,
		"Испытательный срок — 3 мес":                                                                  false,
		"Я не могу общаться на выбранные вами темы":                                                   true, // GigaChat's own refusal
		"Что-то в вашем вопросе меня смущает. Может, поговорим на другую тему?":                       true,
		strings.Repeat("Длинный ответ о неустойке. ", 15) + "не могу общаться на выбранные вами темы": false,
		"": false,
	} {
		if got := IsOffTopicReply(in); got != want {
			t.Errorf("IsOffTopicReply(%q) = %v", in, got)
		}
	}
	// While the stream is short, it may still turn into the marker.
	for in, want := range map[string]bool{"": true, "[[": true, " [[OFF": true, "[O": true, "**OFF": true, "Исп": false, "[[OFFTOPIC]]": false, "Да": false, "[1": false} {
		if got := MayBecomeOffTopic(in); got != want {
			t.Errorf("MayBecomeOffTopic(%q) = %v", in, got)
		}
	}
}

func TestCyrillicWordBounds(t *testing.T) {
	// Short legal stems must not match inside other words.
	for _, q := range []string{"Напиши функцию поиска на Python", "Реши задачу про риски и шансы в игре", "Напиши стих про посуду"} {
		if !ObviouslyOffTopic(q) {
			t.Errorf("an inner stem let it through: %q", q)
		}
	}
}

// The text before an off-topic marker the model appended after its answer.
func TestBeforeMarker(t *testing.T) {
	for in, want := range map[string]string{
		"Срок испытания до трёх месяцев (ст. 70 ТК РФ).\n\n[[OFFTOPIC]]":  "Срок испытания до трёх месяцев (ст. 70 ТК РФ).",
		"Ответ.\n[[OFFTOPIC]] если нужен точный срок, уточните у юриста.": "Ответ.",
		"Ответ. **OFF-TOPIC**": "Ответ.",
		"[[OFFTOPIC]]":         "",
		"Ответ без метки.":     "Ответ без метки.",
	} {
		if got := BeforeMarker(in); got != want {
			t.Errorf("BeforeMarker(%q) = %q, want %q", in, got, want)
		}
	}
}

// The model must not append the marker to a legal answer.
func TestTopicRuleSaysMarkerOnlyInsteadOfAnswer(t *testing.T) {
	if !strings.Contains(TopicRule, "вместо ответа") {
		t.Fatal("TopicRule must say the marker replaces the whole answer")
	}
}

func TestHoldOffTopicTail(t *testing.T) {
	for in, want := range map[string]string{
		"Ответ.\n\n[[OFF":   "Ответ.\n\n",
		"Ответ. **OFF":      "Ответ. ",
		"Ответ. [в рублях]": "Ответ. [в рублях]",
		"Ответ.":            "Ответ.",
	} {
		if got := HoldOffTopicTail(in); got != want {
			t.Errorf("HoldOffTopicTail(%q) = %q, want %q", in, got, want)
		}
	}
}
