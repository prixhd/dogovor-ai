package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
)

func TestAIDocumentsAndConversations(t *testing.T) {
	s := newStore(t)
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
	list, err := s.ListConversations(ctx, u.ID, 25, 0)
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
	if list, _ := s.ListConversations(ctx, u.ID, 25, 0); len(list) != 0 {
		t.Fatal("conversation should be gone")
	}
}

func TestSaveAITurn(t *testing.T) {
	s := newStore(t)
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

// Audit 09.12: AI questions, answers and conversation titles are sealed at
// rest; a database dump without DATA_KEY shows none of the text.
func TestAIHistoryIsEncryptedAtRest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	const q, a = "Вопрос про ООО «Секрет» и договор", "Ответ про ООО «Секрет»"
	id, err := s.SaveAITurn(ctx, u.ID, nil, "chat", q, nil, AITurn{Question: q, Answer: a})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.AddAIMessage(ctx, u.ID, id, "user", "Ещё про «Секрет»", nil); err != nil {
		t.Fatal(err)
	}
	var plain int
	if err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM ai_messages WHERE conversation_id = $1 AND (content <> '' OR content_enc IS NULL OR position(convert_to('Секрет', 'UTF8') in content_enc) > 0))
		+ (SELECT count(*) FROM ai_conversations WHERE id = $1 AND (title <> '' OR title_enc IS NULL))`, id).Scan(&plain); err != nil {
		t.Fatal(err)
	}
	if plain != 0 {
		t.Fatalf("%d rows keep plain text", plain)
	}
	c, msgs, err := s.GetConversation(ctx, u.ID, id)
	if err != nil || c.Title != q || len(msgs) != 3 || msgs[0].Content != q || msgs[1].Content != a {
		t.Fatalf("read back: %v %+v %+v", err, c, msgs)
	}
	list, err := s.ListConversations(ctx, u.ID, 25, 0)
	if err != nil || len(list) != 1 || list[0].Title != q {
		t.Fatalf("list: %v %+v", err, list)
	}
	// Another owner's id in the associated data does not open the rows.
	other := newUser(t, s)
	if _, err := s.DB.Exec(ctx, `UPDATE ai_conversations SET owner_id = $2 WHERE id = $1`, id, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetConversation(ctx, other.ID, id); err == nil {
		t.Fatal("rows moved to another owner still decrypt")
	}
}
