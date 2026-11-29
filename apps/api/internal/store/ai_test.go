package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/dogovor-ai/api/internal/testutil"
)

func TestAIDocumentsAndConversations(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	other, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")

	body := json.RawMessage(`[{"id":"b1","style":"title","text":"ДОГОВОР"}]`)
	doc, err := s.CreateAIDocument(ctx, u.ID, "Договор хранения", body)
	if err != nil || doc.TemplateSlug != "" || doc.TemplateVersion != 0 || len(doc.Body) == 0 {
		t.Fatalf("ai doc: %v %+v", err, doc)
	}
	dup, err := s.DuplicateDocument(ctx, u.ID, doc.ID)
	if err != nil || string(dup.Body) == "" {
		t.Fatalf("duplicate keeps body: %v %s", err, dup.Body)
	}

	c, err := s.CreateConversation(ctx, u.ID, "draft", "Договор хранения", &doc.ID)
	if err != nil || c.Kind != "draft" || c.DocumentID == nil {
		t.Fatalf("conversation: %v %+v", err, c)
	}
	if err := s.AddAIMessage(ctx, u.ID, c.ID, "user", "Нужен договор хранения", nil); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAIMessage(ctx, u.ID, c.ID, "assistant", "Составил", json.RawMessage(`[{"ref":"ст. 886 ГК РФ"}]`)); err != nil {
		t.Fatal(err)
	}
	if err := s.AddAIMessage(ctx, other.ID, c.ID, "user", "чужой", nil); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign add: %v", err)
	}
	got, msgs, err := s.GetConversation(ctx, u.ID, c.ID)
	if err != nil || got.ID != c.ID || len(msgs) != 2 || msgs[0].Role != "user" || string(msgs[1].Citations) == "[]" {
		t.Fatalf("get: %v %+v %+v", err, got, msgs)
	}
	if _, _, err := s.GetConversation(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign get: %v", err)
	}
	list, err := s.ListConversations(ctx, u.ID)
	if err != nil || len(list) != 1 {
		t.Fatalf("list: %v %d", err, len(list))
	}

	// Deleting the document keeps the conversation, without the link.
	if err := s.DeleteDocument(ctx, u.ID, doc.ID); err != nil {
		t.Fatal(err)
	}
	got, _, _ = s.GetConversation(ctx, u.ID, c.ID)
	if got.DocumentID != nil {
		t.Fatalf("document link should be cleared: %v", got.DocumentID)
	}
	if err := s.DeleteConversation(ctx, other.ID, c.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("foreign delete: %v", err)
	}
	if err := s.DeleteConversation(ctx, u.ID, c.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.ListConversations(ctx, u.ID); len(list) != 0 {
		t.Fatal("conversation should be gone")
	}
}

func TestSaveAITurn(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	other, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	turn := AITurn{Question: "вопрос", Answer: "ответ", Citations: json.RawMessage(`[{"ref":"ст. 70 ТК РФ"}]`)}

	id, err := s.SaveAITurn(ctx, u.ID, nil, "chat", "вопрос", nil, turn)
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.SaveAITurn(ctx, u.ID, &id, "chat", "ignored", nil, turn)
	if err != nil || again != id {
		t.Fatalf("continue: %v %v", err, again)
	}
	if _, msgs, _ := s.GetConversation(ctx, u.ID, id); len(msgs) != 4 {
		t.Fatalf("messages: %d", len(msgs))
	}
	// A foreign, deleted or other-kind id starts a new conversation instead.
	foreign, err := s.SaveAITurn(ctx, other.ID, &id, "chat", "чужой", nil, turn)
	if err != nil || foreign == id {
		t.Fatalf("foreign id must not be reused: %v", err)
	}
	if _, msgs, _ := s.GetConversation(ctx, u.ID, id); len(msgs) != 4 {
		t.Fatal("foreign turn leaked into the conversation")
	}
	draft, _ := s.SaveAITurn(ctx, u.ID, nil, "draft", "док", nil, turn)
	if got, _ := s.SaveAITurn(ctx, u.ID, &draft, "chat", "в черновик", nil, turn); got == draft {
		t.Fatal("chat must not be appended to a draft conversation")
	}
	_ = s.DeleteConversation(ctx, u.ID, id)
	if got, err := s.SaveAITurn(ctx, u.ID, &id, "chat", "после удаления", nil, turn); err != nil || got == id {
		t.Fatalf("deleted id: %v %v", err, got)
	}
}
