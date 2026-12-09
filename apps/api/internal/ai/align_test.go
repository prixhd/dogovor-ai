package ai

import (
	"fmt"
	"testing"

	"github.com/dogovor-ai/api/internal/tmpl"
)

func supplyBlocks() []tmpl.Block {
	texts := []string{
		"ДОГОВОР ПОСТАВКИ № 7",
		"1. Поставщик обязуется передать Покупателю товар, а Покупатель обязуется принять и оплатить его.",
		"2. Цена товара составляет 500 000 рублей и оплачивается в течение 10 дней после поставки.",
		"3. За просрочку оплаты Покупатель уплачивает неустойку в размере 1% от суммы долга за каждый день.",
		"4. Поставщик вправе в одностороннем порядке изменить цену товара.",
		"5. Договор вступает в силу с момента подписания.",
	}
	out := make([]tmpl.Block, len(texts))
	for i, t := range texts {
		out[i] = tmpl.Block{ID: "b" + string(rune('1'+i)), Style: "para", Text: t}
	}
	return out
}

func TestAlignFindingsMovesShiftedFindings(t *testing.T) {
	// The case seen on GigaChat-4 (09.12): ids shifted by one.
	in := []Finding{
		{Block: "b3", Risk: "Неустойка 1% от суммы долга за каждый день просрочки явно несоразмерна", Suggestion: "Снизить размер неустойки", Op: "replace", Text: "За просрочку оплаты Покупатель уплачивает неустойку 0,1% в день."},
		{Block: "b4", Risk: "Поставщик вправе в одностороннем порядке изменить цену после заключения договора", Suggestion: "Зафиксировать твёрдую цену", Op: "delete"},
	}
	out := AlignFindings(in, supplyBlocks())
	if out[0].Block != "b4" || out[1].Block != "b5" {
		t.Fatalf("not moved: %s, %s", out[0].Block, out[1].Block)
	}
	if out[0].Op != "replace" || out[1].Op != "delete" {
		t.Fatalf("a clear move keeps the edit: %+v", out)
	}
}

func TestAlignFindingsKeepsCorrectOnes(t *testing.T) {
	in := []Finding{
		{Block: "b4", Risk: "Неустойка 1% в день за просрочку оплаты несоразмерна", Suggestion: "Снизить неустойку", Op: "none"},
		{Block: "b5", Risk: "Поставщик в одностороннем порядке меняет цену товара", Suggestion: "Убрать пункт", Op: "delete"},
		// A missing term: little in common with any paragraph, an insert stays.
		{Block: "b2", Risk: "Не указаны наименование и количество", Suggestion: "Добавить спецификацию", Op: "insert", Text: "Наименование и количество определяются спецификацией."},
	}
	out := AlignFindings(in, supplyBlocks())
	for i, want := range []string{"b4", "b5", "b2"} {
		if out[i].Block != want {
			t.Fatalf("finding %d moved to %s", i, out[i].Block)
		}
	}
	if out[2].Op != "insert" {
		t.Fatalf("insert lost: %+v", out[2])
	}
}

func TestAlignFindingsFollowsPointNumber(t *testing.T) {
	in := []Finding{{Block: "b2", Risk: "Пункт 4 позволяет менять условия без согласия", Suggestion: "Удалить п. 4", Op: "delete"}}
	if out := AlignFindings(in, supplyBlocks()); out[0].Block != "b5" {
		t.Fatalf("point number ignored: %s", out[0].Block)
	}
}

// A delete or replace the paragraph does not match, with no clear neighbour,
// stays as advice: removing the wrong paragraph is worse than no button.
func TestAlignFindingsUnclearEditBecomesAdvice(t *testing.T) {
	in := []Finding{{Block: "b6", Risk: "Срок исковой давности не согласован", Suggestion: "Убрать", Op: "delete"}}
	out := AlignFindings(in, supplyBlocks())
	if out[0].Block != "b6" || out[0].Op != "none" {
		t.Fatalf("unclear delete: %+v", out[0])
	}
}

func TestPointRefsSkipLawReferences(t *testing.T) {
	got := pointRefs("Неустойка по п. 1 ст. 333 ГК РФ может быть снижена; см. пункт 4.1 и п. 2.")
	if got["1"] || !got["4.1"] || !got["2"] || len(got) != 2 {
		t.Fatalf("refs: %v", got)
	}
}

// A longer lease seen on GigaChat-4 (09.12): ids shifted by two (the model
// took point numbers for ids) and once by four.
func TestAlignFindingsOnALongerContract(t *testing.T) {
	texts := []string{
		"ДОГОВОР АРЕНДЫ КВАРТИРЫ",
		"г. Казань, 1 декабря 2026 г.",
		"1. Арендодатель передаёт Арендатору во временное владение и пользование квартиру общей площадью 54 кв. м.",
		"2. Квартира передаётся вместе с мебелью и бытовой техникой по акту приёма-передачи.",
		"3. Арендная плата составляет 45 000 рублей в месяц и вносится не позднее 5-го числа текущего месяца.",
		"4. Арендодатель вправе в любой момент повысить арендную плату, уведомив Арендатора за один день.",
		"5. Коммунальные платежи и электроэнергию оплачивает Арендатор по показаниям счётчиков.",
		"6. Арендатор вносит обеспечительный платёж 90 000 рублей, который не возвращается ни при каких условиях.",
		"7. Арендодатель вправе входить в квартиру без предупреждения в любое время суток.",
		"8. Арендатор не вправе прописывать в квартире третьих лиц и заводить домашних животных.",
		"9. Капитальный и текущий ремонт квартиры полностью производит Арендатор за свой счёт.",
		"10. За просрочку арендной платы Арендатор уплачивает пеню 5% от суммы долга за каждый день.",
		"11. Арендодатель вправе расторгнуть договор в одностороннем порядке без объяснения причин.",
		"12. Договор заключён на 11 месяцев и вступает в силу с момента подписания.",
	}
	blocks := make([]tmpl.Block, len(texts))
	for i, t := range texts {
		blocks[i] = tmpl.Block{ID: fmt.Sprintf("b%d", i+1), Style: "para", Text: t}
	}
	cases := []struct{ at, want, risk string }{
		{"b6", "b8", "Условие о невозврате обеспечительного платежа ни при каких условиях противоречит закону"},
		{"b10", "b12", "Неустойка 5% за каждый день просрочки явно несоразмерна последствиям нарушения"},
		{"b7", "b9", "Право арендодателя входить в квартиру без предупреждения в любое время нарушает право арендатора"},
		{"b11", "b13", "Одностороннее расторжение без объяснения причин ограничивает права арендатора"},
		{"b13", "b9", "Вход в квартиру без предупреждения в любое время суток нарушает право арендатора на владение"},
		{"b14", "b10", "Запрет прописывать третьих лиц и заводить домашних животных может быть необоснованным"},
		{"b6", "b6", "Арендодатель вправе в любой момент повысить плату с уведомлением за один день"},
	}
	for _, c := range cases {
		out := AlignFindings([]Finding{{Block: c.at, Risk: c.risk, Op: "none"}}, blocks)
		if out[0].Block != c.want {
			t.Errorf("%s → %s, want %s: %s", c.at, out[0].Block, c.want, c.risk)
		}
	}
}
