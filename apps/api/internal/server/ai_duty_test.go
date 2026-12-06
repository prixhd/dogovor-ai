package server

import (
	"context"
	"strings"
	"testing"
)

// chatTurns sends a whole dialogue (user and assistant turns, oldest first).
func chatTurns(c *client, turns ...string) resp {
	msgs := make([]map[string]string, len(turns))
	for i, t := range turns {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		msgs[i] = map[string]string{"role": role, "content": t}
	}
	return c.do("POST", "/ai/chat", map[string]any{"messages": msgs})
}

// Client, 04.12 (п. 13): the duty in the chat comes from the calculator; the
// model is told the exact sums and must not count them itself.
func TestChatGivesTheCalculatorsDuty(t *testing.T) {
	p := &replyAs{reply: "Пошлина составит 15 000 ₽ в суде общей юрисдикции (ст. 333.19 НК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей?", nil)
	if r.Code != 200 {
		t.Fatalf("chat: %d %s", r.Code, r.Body)
	}
	if !strings.Contains(p.system, "<duty>") || !strings.Contains(p.system, "15 000 ₽") || !strings.Contains(p.system, "30 000 ₽") {
		t.Fatalf("the model was not given the calculator's sums:\n%s", p.system)
	}
	for _, want := range []string{`"duty":{`, `"amount":500000`, `"court":"general"`, `"duty":15000`, `"court":"arbitration"`, `"duty":30000`, `"href":"/calculator?tab=duty\u0026amount=500000\u0026court=general\u0026kind=claim"`} {
		if !strings.Contains(r.Body, want) {
			t.Fatalf("done has no %s: %s", want, r.Body)
		}
	}
}

// Without an amount the model asks for it; there is no card.
func TestChatAsksForTheClaimAmount(t *testing.T) {
	p := &replyAs{reply: "Назовите цену иска и суд, и я скажу размер пошлины по ст. 333.19 НК РФ."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Сколько стоит госпошлина за иск?", nil)
	if !strings.Contains(p.system, "цена иска не названа") || strings.Contains(p.system, "<duty>") {
		t.Fatalf("the model was not told to ask for the amount:\n%s", p.system)
	}
	if strings.Contains(r.Body, `"duty":{`) {
		t.Fatalf("a card without an amount: %s", r.Body)
	}
}

// The amount may come in the answer to the model's question.
func TestChatTakesTheAmountFromTheNextTurn(t *testing.T) {
	p := &replyAs{reply: "В арбитражном суде пошлина составит 30 000 ₽ (ст. 333.21 НК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chatTurns(newClient(t, ts), "Какая госпошлина в арбитраж?", "Назовите цену иска.", "500 тысяч")
	if !strings.Contains(r.Body, `"duty":{`) || !strings.Contains(r.Body, `"duty":30000`) || strings.Contains(r.Body, `"court":"general"`) {
		t.Fatalf("no arbitration card from the next turn: %s", r.Body)
	}
}

// Any other question gets neither the block nor the card.
func TestChatWithoutDutyQuestionHasNoDuty(t *testing.T) {
	p := &replyAs{reply: "Направьте претензию (ст. 309 ГК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Как взыскать долг 500 000 рублей по договору?", nil)
	if strings.Contains(p.system, "<duty>") || strings.Contains(p.system, "цена иска не названа") || strings.Contains(r.Body, `"duty":{`) {
		t.Fatalf("duty where nobody asked: %s\n%s", r.Body, p.system)
	}
}

// The demo provider (no model) answers with the calculator's sums too.
func TestStubChatNamesTheDuty(t *testing.T) {
	ts, _ := newTestServer(t)
	r := chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей?", nil)
	if !strings.Contains(r.Body, "15") || !strings.Contains(r.Body, "000 ₽") || !strings.Contains(r.Body, "калькулятор") {
		t.Fatalf("demo answer without the sums: %s", r.Body)
	}
}

// Several amounts: the model asks for the total claim price; no card.
func TestChatAsksForTheTotalWhenSeveralAmounts(t *testing.T) {
	p := &replyAs{reply: "Назовите общую цену иска (ст. 333.19 НК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "госпошлина за иск: долг 500 000 и неустойка 50 000 рублей", nil)
	if !strings.Contains(p.system, "общую цену иска") || strings.Contains(p.system, "<duty>") || strings.Contains(r.Body, `"duty":{`) {
		t.Fatalf("not asked for the total:\n%s\n%s", p.system, r.Body)
	}
}

// A claim the calculator does not cover: no sums, a lawyer instead.
func TestChatDoesNotCountUnsupportedClaims(t *testing.T) {
	p := &replyAs{reply: "Здесь действуют особые правила (ст. 333.36 НК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "госпошлина за иск о защите прав потребителей на 200 000 рублей", nil)
	if !strings.Contains(p.system, "калькулятор сервиса этот случай не считает") || strings.Contains(p.system, "<duty>") || strings.Contains(r.Body, `"duty":{`) {
		t.Fatalf("an unsupported claim got sums:\n%s\n%s", p.system, r.Body)
	}
}

// Inside a document the chat is about that document: no duty logic.
func TestDocumentChatHasNoDuty(t *testing.T) {
	p := &replyAs{reply: "Пункт 1.1 в порядке (ст. 807 ГК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей?", map[string]any{"templateSlug": "zaym", "data": map[string]any{}})
	if strings.Contains(p.system, "<duty>") || strings.Contains(r.Body, `"duty":{`) {
		t.Fatalf("duty inside a document:\n%s", r.Body)
	}
}

// The rules let the model cite the tax code articles of the calculator.
func TestChatRulesAllowTaxCodeCitations(t *testing.T) {
	p := &replyAs{reply: "Пошлина составит 15 000 ₽ (ст. 333.19 НК РФ)."}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	chat(newClient(t, ts), "Какая госпошлина за иск на 500 000 рублей?", nil)
	if !strings.Contains(p.system, "«ст. N НК РФ»") || !strings.Contains(p.system, "расчёта калькулятора") {
		t.Fatalf("the rules do not allow the duty's articles:\n%s", p.system)
	}
}

// A saved conversation shows the duty card again, only under the answer
// to the duty question.
func TestHistoryKeepsTheDutyCard(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	r := chatIn(c, "Как взыскать долг по договору?", "")
	m := convIDRe.FindStringSubmatch(r.Body)
	if m == nil {
		t.Fatalf("no conversation: %s", r.Body)
	}
	chatIn(c, "Какая госпошлина за иск на 500 000 рублей?", m[1])
	var got struct {
		Messages []struct {
			Role string
			Duty *struct {
				Amount  int64
				Href    string
				Results []struct {
					Court string
					Duty  int64
				}
			}
		}
	}
	c.do("GET", "/ai/conversations/"+m[1], nil).JSON(t, &got)
	if len(got.Messages) != 4 {
		t.Fatalf("messages: %+v", got.Messages)
	}
	if got.Messages[1].Duty != nil || got.Messages[0].Duty != nil || got.Messages[2].Duty != nil {
		t.Fatalf("a card where there was none: %+v", got.Messages)
	}
	d := got.Messages[3].Duty
	if d == nil || d.Amount != 500000 || len(d.Results) != 2 || d.Results[0].Duty != 15000 || d.Href == "" {
		t.Fatalf("no card in history: %+v", d)
	}
}

// The card is kept with the answer: after the rates change, history shows
// the sums the chat showed, not a recount by the new rates.
func TestHistoryKeepsTheCardAsShown(t *testing.T) {
	ts, s := newTestServer(t)
	restoreDutyRates(t, s)
	c := newClient(t, ts)
	c.register()
	r := chatIn(c, "Какая госпошлина за иск на 500 000 рублей в арбитраж?", "")
	m := convIDRe.FindStringSubmatch(r.Body)
	if m == nil || !strings.Contains(r.Body, `"duty":30000`) {
		t.Fatalf("chat: %s", r.Body)
	}
	if _, err := s.DB.Exec(context.Background(), `UPDATE duty_rates SET ours = jsonb_set(ours, '{arbitration,bands,1,rate}', '0.1')`); err != nil {
		t.Fatal(err)
	}
	h := c.do("GET", "/ai/conversations/"+m[1], nil)
	if !strings.Contains(h.Body, `"duty":30000`) || strings.Contains(h.Body, `"duty":50000`) {
		t.Fatalf("history recounted the card: %s", h.Body)
	}
}
