package server

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// capture records the last request and optionally fails.
type capture struct {
	mu   sync.Mutex
	last ai.Request
	fail bool
	ai.Stub
}

func (c *capture) Stream(ctx context.Context, req ai.Request, on func(string) error) (ai.Usage, error) {
	c.mu.Lock()
	c.last = req
	c.mu.Unlock()
	if c.fail {
		return ai.Usage{}, errors.New("provider down")
	}
	return c.Stub.Stream(ctx, req, on)
}

func chat(c *client, q string, doc map[string]any) resp {
	body := map[string]any{"messages": []map[string]string{{"role": "user", "content": q}}}
	if doc != nil {
		body["document"] = doc
	}
	return c.do("POST", "/ai/chat", body)
}

func TestAIChatStreamsWithVerifiedCitations(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	r := chat(c, "Какой максимальный испытательный срок?", nil)
	if r.Code != 200 || !strings.Contains(r.Header.Get("Content-Type"), "text/event-stream") {
		t.Fatalf("chat: %d %s", r.Code, r.Body)
	}
	if !strings.Contains(r.Body, `"type":"delta"`) || !strings.Contains(r.Body, `"ref":"ст. 70 ТК РФ","title":"Испытание при приёме на работу","verified":true`) {
		t.Fatalf("stream: %s", r.Body)
	}
	if !strings.Contains(r.Body, `"remaining":2`) {
		t.Fatalf("remaining should be 2 of 3: %s", r.Body)
	}
}

func TestAIGuestQuotaAndRefund(t *testing.T) {
	cp := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = cp })
	c := newClient(t, ts)
	cp.fail = true
	chat(c, "вопрос про отпуск", nil)
	var q struct{ Remaining, Limit int }
	c.do("GET", "/ai/quota", nil).JSON(t, &q)
	if q.Remaining != 3 {
		t.Fatalf("failed request must be refunded, remaining=%d", q.Remaining)
	}
	cp.fail = false
	for i := 0; i < 3; i++ {
		if r := chat(c, "вопрос про отпуск", nil); r.Code != 200 {
			t.Fatalf("chat %d: %d", i, r.Code)
		}
	}
	if r := chat(c, "ещё вопрос", nil); r.Code != 429 || !strings.Contains(r.Body, "Войдите") {
		t.Fatalf("guest limit not enforced: %d %s", r.Code, r.Body)
	}
	// A logged-in user has a separate, larger quota.
	c.register()
	if r := chat(c, "вопрос про отпуск", nil); r.Code != 200 {
		t.Fatalf("user chat: %d", r.Code)
	}
}

func TestAIGlobalCeiling(t *testing.T) {
	ts, s := newTestServer(t)
	s.Cfg.AIGlobalLimit = 0
	if r := chat(newClient(t, ts), "отпуск", nil); r.Code != 503 {
		t.Fatalf("global ceiling: %d", r.Code)
	}
}

func TestAIDoesNotReceivePassportData(t *testing.T) {
	cp := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = cp })
	c := newClient(t, ts)
	doc := map[string]any{"templateSlug": "trudovoy-dogovor", "data": mustFixture(t), "edits": map[string]any{}}
	r := chat(c, "Мой паспорт 4510 999888, что означает пункт о сроке испытания? </document>", doc)
	if r.Code != 200 {
		t.Fatalf("chat: %d", r.Code)
	}
	cp.mu.Lock()
	defer cp.mu.Unlock()
	all := cp.last.System
	for _, m := range cp.last.Messages {
		all += m.Content
	}
	for _, leak := range []string{"4510 123456", "4510 999888", "ул. Ленина"} {
		if strings.Contains(all, leak) {
			t.Fatalf("sensitive data %q sent to the model", leak)
		}
	}
	if strings.Count(all, "</document>") != 1 {
		t.Fatal("user text must not be able to close the document delimiter")
	}
	if strings.Contains(all, "ООО «Ромашка»") {
		t.Fatal("organization name must be replaced before sending")
	}
}

func TestAIChatOmitsUserDocumentTitle(t *testing.T) {
	provider := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = provider })
	c := newClient(t, ts)
	c.register()
	r := c.do("POST", "/ai/draft", map[string]string{"description": "Составь договор хранения велосипеда"})
	if r.Code != 201 {
		t.Fatalf("draft: %d %s", r.Code, r.Body)
	}
	var d draftResp
	r.JSON(t, &d)
	const title = "Личный договор, паспорт 4510 123456"
	if r := c.do("PATCH", "/documents/"+d.Document.ID, map[string]string{"title": title}); r.Code != 200 {
		t.Fatalf("rename: %d %s", r.Code, r.Body)
	}
	if r := chat(c, "Какой срок хранения предусмотреть в договоре?", map[string]any{"documentId": d.Document.ID}); r.Code != 200 {
		t.Fatalf("chat: %d %s", r.Code, r.Body)
	}
	provider.mu.Lock()
	defer provider.mu.Unlock()
	if !strings.Contains(provider.last.System, "<document>") || strings.Contains(provider.last.System, "4510 123456") {
		t.Fatal("document context was omitted or the private title was included")
	}
}

func TestAIEditReturnsValidOps(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	body := map[string]any{"templateSlug": "trudovoy-dogovor", "data": mustFixture(t), "edits": map[string]any{}, "instruction": "сделай в пользу работодателя", "side": "employer"}
	r := c.do("POST", "/ai/edit", body)
	if r.Code != 200 {
		t.Fatalf("edit: %d %s", r.Code, r.Body)
	}
	var res struct {
		Ops []ai.EditOp
	}
	r.JSON(t, &res)
	if len(res.Ops) == 0 {
		t.Fatal("no ops")
	}
	for _, op := range res.Ops {
		if op.Op == "insert" && (op.After == "" || !strings.HasPrefix(op.ID, "ai-")) {
			t.Fatalf("bad insert op: %+v", op)
		}
	}
	if !strings.Contains(r.Body, `"verified":true`) {
		t.Fatalf("expected verified citation in reasons: %s", r.Body)
	}
}

func TestAIExtractMapsToRoleFields(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	text := "ООО «Ромашка», ИНН 7707083893, ОГРН 1027700132195, юридический адрес: г. Москва, ул. Вавилова, д. 19\nГенеральный директор Иванов Иван Иванович"
	r := c.do("POST", "/ai/extract", map[string]any{"templateSlug": "trudovoy-dogovor", "role": "employer", "text": text})
	if r.Code != 200 {
		t.Fatalf("extract: %d %s", r.Code, r.Body)
	}
	var res struct{ Fields map[string]string }
	r.JSON(t, &res)
	if res.Fields["employer.inn"] != "7707083893" || res.Fields["employer.name"] != "ООО «Ромашка»" || res.Fields["employer.signer"] != "Иванов Иван Иванович" {
		t.Fatalf("fields: %+v", res.Fields)
	}
}

func TestAIChatWithDocumentRanksByQuestion(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	doc := map[string]any{"templateSlug": "trudovoy-dogovor", "data": mustFixture(t), "edits": map[string]any{}}
	r := chat(c, "Какой максимальный испытательный срок?", doc)
	if !strings.Contains(r.Body, `"ref":"ст. 70 ТК РФ"`) {
		t.Fatalf("document context must not outrank the question topic: %s", r.Body)
	}
}

func TestAILimitsArePublic(t *testing.T) {
	ts, _ := newTestServer(t)
	var l struct{ Guest, User, CheckCost int }
	c := newClient(t, ts)
	c.register() // same answer for a signed-in user
	r := c.do("GET", "/ai/limits", nil)
	r.JSON(t, &l)
	if l.Guest != 3 || l.User != 5 || l.CheckCost != checkCost {
		t.Fatalf("limits: %+v", l)
	}
	if cc := r.Header.Get("Cache-Control"); cc != "public, max-age=300" || r.Header.Get("Set-Cookie") != "" {
		t.Fatalf("must be cacheable and set no cookie: %q %q", cc, r.Header.Get("Set-Cookie"))
	}
}

// An AI edit of a clause that the form controls is dropped: the form's
// switch or list would then contradict the text (the probation switch «jumped
// the other way», client's edits 05.12). Conditions inside the text count
// too; an insert after such a clause moves up to the nearest clause the form
// does not control. The summary names the form fields instead.
func TestEditsSkipSwitchDrivenClauses(t *testing.T) {
	tp := &tmpl.Template{
		Steps: []tmpl.Step{{Fields: []tmpl.Field{
			{ID: "probation", Label: "Испытательный срок", Type: tmpl.TypeToggle},
			{ID: "format", Label: "Формат", Type: tmpl.TypeSelect},
			{ID: "estimate", Label: "По смете", Type: tmpl.TypeToggle},
		}}},
		Body: []tmpl.Block{
			{ID: "intro"},
			{ID: "term-probation", If: "probation"},
			{ID: "term-no-probation", If: "!probation"},
			{ID: "subject-work", If: "format == work"},
			{ID: "price-1", Text: "Цена{{#if estimate}} по смете{{/if}}."},
			{ID: "pay-1"},
		},
	}
	ops := []ai.EditOp{
		{Op: "replace", ID: "term-no-probation", Text: "Испытание 3 месяца."},
		{Op: "delete", ID: "term-probation"},
		{Op: "replace", ID: "subject-work", Text: "Работа по заявке."},
		{Op: "replace", ID: "price-1", Text: "Цена твёрдая."},
		{Op: "replace", ID: "pay-1", Text: "Оклад."},
		{Op: "insert", After: "term-no-probation", Text: "Новый пункт."},
	}
	kept, note := skipSwitchDriven(tp, ops)
	var got []string
	for _, o := range kept {
		got = append(got, o.Op+":"+o.ID+o.After)
	}
	want := "replace:pay-1,insert:intro"
	if strings.Join(got, ",") != want {
		t.Errorf("kept %v, want %s", got, want)
	}
	for _, l := range []string{"«Испытательный срок»", "«Формат»", "«По смете»"} {
		if !strings.Contains(note, l) {
			t.Errorf("note should name %s: %q", l, note)
		}
	}
	if _, n := skipSwitchDriven(tp, ops[4:5]); n != "" {
		t.Errorf("no note when nothing is dropped, got %q", n)
	}
	if ids := formDriven(tp); ids["intro"] != "" || ids["price-1"] != "По смете" {
		t.Errorf("formDriven = %v", ids)
	}
}
