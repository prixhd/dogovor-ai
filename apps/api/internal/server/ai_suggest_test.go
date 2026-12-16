package server

import (
	"context"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
)

// replyAs answers every chat with a fixed text, streamed in small pieces
// (so a marker arrives split across deltas, as from a real model).
type replyAs struct {
	ai.Stub
	reply  string
	system string
}

func (p *replyAs) Stream(ctx context.Context, req ai.Request, on func(string) error) (ai.Usage, error) {
	p.system = req.System
	r := []rune(p.reply)
	for i := 0; i < len(r); i += 3 {
		j := min(i+3, len(r))
		if err := on(string(r[i:j])); err != nil {
			return ai.Usage{}, err
		}
	}
	return ai.Usage{CompletionTokens: len(r) / 4}, nil
}

// The model's marker becomes a document card in "done"; the user never
// sees the marker itself.
func TestChatSuggestsCatalogDocument(t *testing.T) {
	p := &replyAs{reply: "Это задолженность по договору (ст. 309 ГК РФ). Сначала направьте должнику претензию.\n[[DOC:pretenziya]]"}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	r := chat(c, "Контрагент не платит по договору поставки, что делать?", nil)
	if r.Code != 200 {
		t.Fatalf("chat: %d %s", r.Code, r.Body)
	}
	if strings.Contains(r.Body, "DOC") || strings.Contains(r.Body, "[[") {
		t.Fatalf("the marker leaked into the stream: %s", r.Body)
	}
	if !strings.Contains(r.Body, `"suggest":{`) || !strings.Contains(r.Body, `"slug":"pretenziya"`) || !strings.Contains(r.Body, `"title":"Досудебная претензия о взыскании долга"`) {
		t.Fatalf("no document card: %s", r.Body)
	}
	if !strings.Contains(p.system, "<catalog>") || !strings.Contains(p.system, "pretenziya") || !strings.Contains(p.system, "[[DOC:") {
		t.Fatalf("the model was not given the catalog and the marker rule:\n%s", p.system)
	}
}

// A slug that is not in the published catalog is never shown: the model
// cannot invent a document.
func TestChatIgnoresUnknownDocument(t *testing.T) {
	p := &replyAs{reply: "Ответ по ст. 309 ГК РФ.\n[[DOC:dogovor-na-lunu]]"}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Вопрос по договору", nil)
	if strings.Contains(r.Body, `"suggest"`) || strings.Contains(r.Body, "dogovor-na-lunu") {
		t.Fatalf("unknown document shown: %s", r.Body)
	}
}

// Inside a document's chat there is no catalog and no card: the user is
// already working on a document.
func TestDocumentChatHasNoSuggestions(t *testing.T) {
	p := &replyAs{reply: "Пункт 1.1 сформулирован верно.\n[[DOC:pretenziya]]"}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Проверь пункт 1.1", map[string]any{"templateSlug": "zaym", "data": map[string]any{}})
	if strings.Contains(p.system, "<catalog>") {
		t.Fatal("a document chat got the catalog")
	}
	if strings.Contains(r.Body, `"suggest"`) || strings.Contains(r.Body, "[[DOC") {
		t.Fatalf("card or marker in a document chat: %s", r.Body)
	}
}

// The saved conversation keeps the answer without the marker.
func TestSavedAnswerHasNoMarker(t *testing.T) {
	p := &replyAs{reply: "Направьте претензию (ст. 309 ГК РФ).\n[[DOC:pretenziya]]"}
	ts, s := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	email := c.register()
	if r := chat(c, "Должник не возвращает долг", nil); r.Code != 200 {
		t.Fatalf("chat: %d", r.Code)
	}
	// History is sealed at rest (09.12): read it back through the store.
	ctx := context.Background()
	u, err := s.Store.UserByEmail(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	convs, err := s.Store.ListConversations(ctx, u.ID, 25, 0)
	if err != nil || len(convs) == 0 {
		t.Fatalf("conversations: %v %d", err, len(convs))
	}
	_, msgs, err := s.Store.GetConversation(ctx, u.ID, convs[0].ID)
	if err != nil || len(msgs) < 2 {
		t.Fatalf("messages: %v %d", err, len(msgs))
	}
	saved := msgs[len(msgs)-1].Content
	if !strings.Contains(saved, "Направьте претензию") || strings.Contains(saved, "DOC") || strings.Contains(saved, "[[") {
		t.Fatalf("saved answer = %q", saved)
	}
}

// Demo mode (no model key): the stub picks a document by the catalog's
// keywords, so the link from chat to the constructor works without a key.
func TestStubSuggestsByKeywords(t *testing.T) {
	ts, _ := newTestServer(t)
	r := chat(newClient(t, ts), "Должник не возвращает долг по договору, что делать?", nil)
	if !strings.Contains(r.Body, `"slug":"pretenziya"`) {
		t.Fatalf("demo mode suggested nothing: %s", r.Body)
	}
}

// An answer that is only the marker still reads as an answer.
func TestMarkerOnlyAnswerGetsText(t *testing.T) {
	p := &replyAs{reply: "[[DOC:pretenziya]]"}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	r := chat(newClient(t, ts), "Нужна претензия должнику", nil)
	if !strings.Contains(r.Body, "подойдёт документ из каталога") || !strings.Contains(r.Body, `"slug":"pretenziya"`) {
		t.Fatalf("stream: %s", r.Body)
	}
}
