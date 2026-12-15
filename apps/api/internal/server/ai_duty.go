package server

import (
	"fmt"
	"github.com/dogovor-ai/api/internal/store"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/calc"
)

// askDutyAmount tells the model to ask for the claim amount: it never counts
// the duty itself (client, 04.12, п. 13).
const askDutyAmount = "\n\nПользователь спрашивает о госпошлине, но цена иска не названа: попроси назвать цену иска и суд (общей юрисдикции или арбитражный). Сам размер пошлины не называй и не считай."

// askDutyTotal: several amounts are named; which of them make up the claim
// price is the user's call, so the user names the total.
const askDutyTotal = "\n\nПользователь спрашивает о госпошлине и называет несколько сумм: попроси назвать общую цену иска — сумму всех требований — и суд. Сам размер пошлины не называй и не считай."

// dutyUnsupported: non-property, exempt and appeal cases have other rules.
const dutyUnsupported = "\n\nПользователь спрашивает о госпошлине по особому делу (неимущественное требование, льгота или жалоба): калькулятор сервиса этот случай не считает. Сумму не называй и не считай; скажи, что здесь особые правила, и предложи уточнить у юриста."

// dutyRatesChanged warns the model while the court's calculator shows other
// arbitration rates than ours and an admin has not looked yet.
const dutyRatesChanged = "Внимание: ставки на сайте арбитражного суда изменились, мы их проверяем. Скажи, что сумма для арбитражного суда может быть неточной, и предложи сверить её с калькулятором суда: " + courtCalcURL + "\n"

// dutyForChat reads a duty question from the user's turns and counts it by
// rates. It returns the system prompt addition and, when an amount is
// named, the card for "done".
func dutyForChat(msgs []ai.Message, rates store.DutyRatesState) (string, map[string]any) {
	var texts []string
	for _, m := range msgs {
		if m.Role == "user" {
			texts = append(texts, m.Content)
		}
	}
	q, ok := calc.ParseDutyQuestion(texts)
	if !ok {
		return "", nil
	}
	switch {
	case q.Unsupported:
		return dutyUnsupported, nil
	case q.Several:
		return askDutyTotal, nil
	}
	rs := q.Results(rates.Ours)
	if rs == nil {
		return askDutyAmount, nil
	}
	doc := "исковое заявление"
	if q.Kind == "order" {
		doc = "заявление о выдаче судебного приказа"
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n\n<duty>\nРасчёт калькулятора сервиса: цена иска %s, документ — %s.\n", calc.Rubles(q.Amount), doc)
	for _, r := range rs {
		fmt.Fprintf(&b, "- %s: %s (%s, %s)\n", r.Label, calc.Rubles(float64(r.Duty)), r.Formula, r.Article)
	}
	verification := ""
	if slices.ContainsFunc(rs, func(r calc.DutyCourtResult) bool { return r.Court == "arbitration" }) {
		verification = dutyCheck(rates.Status, rates.MatchedAt, time.Now())
		switch verification {
		case store.RequisitesMismatch:
			b.WriteString(dutyRatesChanged)
		case "stale":
			b.WriteString("Предупреди, что свежей сверки арбитражных ставок нет. Предложи проверить сумму на сайте суда.\n")
		case store.RequisitesCheckFailed:
			b.WriteString("Предупреди, что последняя сверка арбитражных ставок не удалась. Предложи проверить сумму на сайте суда.\n")
		}
	}
	b.WriteString("</duty>\nНазови пользователю ровно суммы из <duty> и коротко объясни, из чего они складываются; сам пошлину не пересчитывай. Если в <duty> две суммы, суд не назван: приведи обе. На статьи из <duty> можно ссылаться.")
	card := map[string]any{"amount": int64(math.Round(q.Amount)), "kind": q.Kind, "results": rs, "href": q.CalculatorHref()}
	if verification != "" {
		card["verification"] = verification
	}
	return b.String(), card
}
