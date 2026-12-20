package server

import (
	"strings"
	"testing"
)

func prefill(c *client, slug, text string) resp {
	return c.do("POST", "/ai/prefill", map[string]any{"templateSlug": slug, "text": text})
}

type prefillOut struct {
	Fields map[string]any `json:"fields"`
	Count  int            `json:"count"`
}

// The model's values are kept only for real, non-sensitive fields of the
// template and only if the questionnaire's own checks accept them.
func TestPrefillKeepsOnlyValidTemplateFields(t *testing.T) {
	p := &replyAs{reply: `{"fields": {
		"amount": "150000",
		"interest_mode": "fixed",
		"interest_rate": "5",
		"lender.name": "Иванов Иван Иванович",
		"lender.passport": "4510 123456",
		"made_up_field": "x",
		"return_date": "в следующем году",
		"lender.inn": "1234567890"
	}}`}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	r := prefill(c, "zaym", "Я одолжил другу Иванову 150 тысяч рублей под 5% годовых, вернёт через год")
	if r.Code != 200 {
		t.Fatalf("prefill: %d %s", r.Code, r.Body)
	}
	var out prefillOut
	r.JSON(t, &out)
	for _, bad := range []string{"lender.name", "lender.passport", "made_up_field", "return_date", "lender.inn"} {
		if _, ok := out.Fields[bad]; ok {
			t.Errorf("%s must be dropped: %v", bad, out.Fields)
		}
	}
	if out.Fields["amount"] != "150000" || out.Fields["interest_mode"] != "fixed" || out.Fields["interest_rate"] != float64(5) {
		t.Fatalf("typed values: %v", out.Fields)
	}
	if out.Count != len(out.Fields) {
		t.Fatalf("fields = %v, count = %d", out.Fields, out.Count)
	}
	if strings.Contains(p.system, "passport") || strings.Contains(p.system, "lender.name") {
		t.Fatal("a sensitive field was offered to the model")
	}
}

// Demo mode: the stub takes the sum from the story, so the constructor can
// show the feature without a model key.
func TestPrefillStubTakesTheSum(t *testing.T) {
	ts, _ := newTestServer(t)
	r := prefill(newClient(t, ts), "pretenziya", "Покупатель не оплатил поставку на 250 000 рублей, срок оплаты прошёл 10 октября")
	var out prefillOut
	r.JSON(t, &out)
	if r.Code != 200 || out.Fields["amount"] != "250000" {
		t.Fatalf("prefill: %d %v", r.Code, out.Fields)
	}
}

func TestPrefillRejectsBadInput(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	if r := prefill(c, "no-such-template", "какой-то длинный текст про договор"); r.Code != 400 {
		t.Fatalf("unknown template: %d", r.Code)
	}
	if r := prefill(c, "zaym", "коротко"); r.Code != 400 {
		t.Fatalf("too short text: %d", r.Code)
	}
}

// A request that failed at the model does not use up the AI quota.
func TestPrefillRefundsOnFailure(t *testing.T) {
	cp := &capture{fail: true}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = cp })
	c := newClient(t, ts)
	if r := prefill(c, "zaym", "Я одолжил другу 150 тысяч рублей на год"); r.Code != 502 {
		t.Fatalf("failed model: %d %s", r.Code, r.Body)
	}
	var q struct{ Remaining int }
	c.do("GET", "/ai/quota", nil).JSON(t, &q)
	if q.Remaining != 3 {
		t.Fatalf("quota not refunded: %d", q.Remaining)
	}
}

// A field its condition hides is still checked on its own: the questionnaire
// may show it once the user picks the option (a 500% rate must not slip in).
func TestPrefillChecksHiddenFieldsAndNumbers(t *testing.T) {
	p := &replyAs{reply: `{"fields": {"interest_rate": "500", "term_months": "NaN", "amount": "150 000,00"}}`}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := prefill(newClient(t, ts), "zaym", "Я одолжил другу 150 тысяч рублей под огромный процент")
	if r.Code != 200 {
		t.Fatalf("prefill: %d %s", r.Code, r.Body)
	}
	var out prefillOut
	r.JSON(t, &out)
	if _, ok := out.Fields["interest_rate"]; ok {
		t.Fatalf("a rate over the field's max got through: %v", out.Fields)
	}
	if out.Fields["amount"] != "150000" {
		t.Fatalf("amount = %v, want 150000", out.Fields["amount"])
	}
}

// Money keeps its value: a decimal part is not glued onto the rubles.
func TestPrefillMoneyIsParsedNotStripped(t *testing.T) {
	for in, want := range map[string]any{"150000.50": "150000,50", "1,5 млн": nil, "-5000": nil, "200 000": "200000", "200000,00": "200000"} {
		got, ok := prefillMoney(in)
		if want == nil && ok {
			t.Errorf("prefillMoney(%q) = %q, want rejected", in, got)
		}
		if want != nil && (!ok || got != want) {
			t.Errorf("prefillMoney(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
}
