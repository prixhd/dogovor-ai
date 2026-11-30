package ai

import "testing"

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
	}
	for _, q := range on {
		if ObviouslyOffTopic(q) {
			t.Errorf("legal question refused: %q", q)
		}
	}
}

func TestOffTopicMarker(t *testing.T) {
	for in, want := range map[string]bool{
		"[[OFFTOPIC]]":          true,
		"  [[OFFTOPIC]]\n":      true,
		"[[offtopic]]":          true,
		"[[OFFTOPIC]] Извините": true,
		"[OFFTOPIC]":            true,
		"**OFFTOPIC**":          true,
		"OFFTOPIC":              true,
		"[1] Сначала договор":   false,
		"Ответ":                 false, // Cyrillic О, not the Latin marker
		"Испытательный срок — 3 мес": false,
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
