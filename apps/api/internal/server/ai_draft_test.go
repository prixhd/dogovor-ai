package server

import (
	"context"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
)

// badDraft returns text that is not a document.
type badDraft struct{ ai.Stub }

func (badDraft) Stream(_ context.Context, _ ai.Request, on func(string) error) (ai.Usage, error) {
	return ai.Usage{}, on("Извините, не могу составить такой документ.")
}

type draftResp struct {
	Document struct {
		ID, Title, TemplateSlug string
		Body                    []struct{ ID, Style, Text string }
	}
	Citations []struct {
		Ref      string
		Verified bool
	}
	ConversationID string
	Remaining      int
}

func TestAIDraftCreatesDocument(t *testing.T) {
	ts, _ := newTestServer(t)
	g := newClient(t, ts)
	if r := g.do("POST", "/ai/draft", map[string]string{"description": "договор хранения велосипеда"}); r.Code != 401 {
		t.Fatalf("guest: %d", r.Code)
	}
	c := newClient(t, ts)
	c.register()
	if r := c.do("POST", "/ai/draft", map[string]string{"description": "   "}); r.Code != 400 {
		t.Fatalf("empty: %d", r.Code)
	}
	r := c.do("POST", "/ai/draft", map[string]string{"description": "договор хранения велосипеда, паспорт 4510 123456"})
	if r.Code != 201 {
		t.Fatalf("draft: %d %s", r.Code, r.Body)
	}
	var d draftResp
	r.JSON(t, &d)
	if d.Document.TemplateSlug != "" || len(d.Document.Body) < 6 || d.Document.Body[0].ID != "b1" || d.ConversationID == "" {
		t.Fatalf("draft response: %+v", d)
	}
	if !strings.Contains(d.Document.Title, "хранения велосипеда") || strings.Contains(d.Document.Title, "Описание") {
		t.Fatalf("title: %q", d.Document.Title)
	}
	if strings.Contains(r.Body, "4510 123456") {
		t.Fatal("passport number must be masked before the model and history")
	}
	if len(d.Citations) == 0 {
		t.Fatalf("expected citations: %s", r.Body)
	}

	// The document is in the cabinet list and the draft is in history.
	var list struct {
		Documents []struct{ ID, TemplateTitle string }
	}
	c.do("GET", "/documents", nil).JSON(t, &list)
	found := false
	for _, x := range list.Documents {
		found = found || (x.ID == d.Document.ID && x.TemplateTitle == "Составлено ИИ")
	}
	if !found {
		t.Fatal("drafted document is not in the list")
	}
	var conv struct {
		Conversation struct{ Kind, DocumentID string }
		Messages     []struct{ Role, Content string }
	}
	c.do("GET", "/ai/conversations/"+d.ConversationID, nil).JSON(t, &conv)
	if conv.Conversation.Kind != "draft" || conv.Conversation.DocumentID != d.Document.ID || len(conv.Messages) != 2 {
		t.Fatalf("draft conversation: %+v", conv)
	}

	// Preview, edits, AI edits and DOCX work without a template.
	id := d.Document.ID
	var pv struct {
		Document  struct{ Blocks []struct{ ID, Num string } }
		Citations []struct {
			Ref      string
			Verified bool
		}
	}
	c.do("POST", "/documents/"+id+"/preview", map[string]any{"edits": map[string]any{}}).JSON(t, &pv)
	if len(pv.Document.Blocks) < 6 || len(pv.Citations) == 0 {
		t.Fatalf("preview with citations: %+v", pv)
	}
	edits := map[string]any{"replaced": map[string]string{"b5": "Предмет договора: хранение велосипеда в гараже."}}
	if r := c.do("PATCH", "/documents/"+id, map[string]any{"edits": edits, "title": "Хранение велосипеда"}); r.Code != 200 {
		t.Fatalf("patch: %d %s", r.Code, r.Body)
	}
	if r := c.do("GET", "/documents/"+id+"/export?format=docx", nil); r.Code != 200 || !strings.Contains(r.Header.Get("Content-Type"), "wordprocessingml") {
		t.Fatalf("export: %d %s", r.Code, r.Body)
	}
	if r := c.do("POST", "/ai/edit", map[string]any{"documentId": id, "edits": edits, "instruction": "добавь пункт о сроке хранения"}); r.Code != 200 || !strings.Contains(r.Body, `"ops"`) {
		t.Fatalf("ai edit: %d %s", r.Code, r.Body)
	}

	// Someone else's document is not reachable.
	o := newClient(t, ts)
	o.register()
	if r := o.do("POST", "/documents/"+id+"/preview", map[string]any{}); r.Code != 404 {
		t.Fatalf("foreign preview: %d", r.Code)
	}
	if r := o.do("POST", "/ai/edit", map[string]any{"documentId": id, "instruction": "добавь пункт"}); r.Code != 400 {
		t.Fatalf("foreign ai edit: %d", r.Code)
	}
}

func TestAIDraftBadModelOutputRefunds(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = badDraft{} })
	c := newClient(t, ts)
	c.register()
	var before struct{ Remaining int }
	c.do("GET", "/ai/quota", nil).JSON(t, &before)
	if r := c.do("POST", "/ai/draft", map[string]string{"description": "договор хранения"}); r.Code != 502 {
		t.Fatalf("bad output: %d %s", r.Code, r.Body)
	}
	var after struct{ Remaining int }
	c.do("GET", "/ai/quota", nil).JSON(t, &after)
	if after.Remaining != before.Remaining {
		t.Fatalf("quota must be refunded: %d → %d", before.Remaining, after.Remaining)
	}
}
