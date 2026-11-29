package server

import (
	"regexp"
	"testing"
)

var convIDRe = regexp.MustCompile(`"conversationId":"([0-9a-f-]{36})"`)

func chatIn(c *client, q, convID string) resp {
	body := map[string]any{"messages": []map[string]string{{"role": "user", "content": q}}}
	if convID != "" {
		body["conversationId"] = convID
	}
	return c.do("POST", "/ai/chat", body)
}

func TestAIChatHistoryForUsers(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	c.register()

	r := chatIn(c, "Какой максимальный испытательный срок?", "")
	m := convIDRe.FindStringSubmatch(r.Body)
	if r.Code != 200 || m == nil {
		t.Fatalf("first answer must carry conversationId: %d %s", r.Code, r.Body)
	}
	id := m[1]
	r = chatIn(c, "А для руководителя?", id)
	if m2 := convIDRe.FindStringSubmatch(r.Body); m2 == nil || m2[1] != id {
		t.Fatalf("same conversation expected: %s", r.Body)
	}

	var list struct {
		Conversations []struct{ ID, Kind, Title string }
	}
	c.do("GET", "/ai/conversations", nil).JSON(t, &list)
	if len(list.Conversations) != 1 || list.Conversations[0].Kind != "chat" || list.Conversations[0].Title != "Какой максимальный испытательный срок?" {
		t.Fatalf("list: %+v", list)
	}
	var got struct {
		Messages []struct {
			Role, Content string
			Citations     []struct{ Ref string }
		}
	}
	c.do("GET", "/ai/conversations/"+id, nil).JSON(t, &got)
	if len(got.Messages) != 4 || got.Messages[0].Role != "user" || got.Messages[1].Role != "assistant" || len(got.Messages[1].Citations) == 0 {
		t.Fatalf("messages: %+v", got.Messages)
	}

	// Another user can neither read nor continue it.
	o := newClient(t, ts)
	o.register()
	if r := o.do("GET", "/ai/conversations/"+id, nil); r.Code != 404 {
		t.Fatalf("foreign read: %d", r.Code)
	}
	// A foreign id starts the other user's own conversation, nothing leaks.
	if r := chatIn(o, "вопрос про отпуск", id); r.Code != 200 || convIDRe.FindStringSubmatch(r.Body)[1] == id {
		t.Fatalf("foreign continue: %d %s", r.Code, r.Body)
	}
	c.do("GET", "/ai/conversations/"+id, nil).JSON(t, &got)
	if len(got.Messages) != 4 {
		t.Fatalf("foreign turn leaked: %d messages", len(got.Messages))
	}

	if r := c.do("DELETE", "/ai/conversations/"+id, nil); r.Code != 204 {
		t.Fatalf("delete: %d", r.Code)
	}
	c.do("GET", "/ai/conversations", nil).JSON(t, &list)
	if len(list.Conversations) != 0 {
		t.Fatalf("after delete: %+v", list)
	}
	// The chat keeps working with the deleted id: a new conversation starts.
	r = chatIn(c, "Сколько дней отпуска?", id)
	if m := convIDRe.FindStringSubmatch(r.Body); r.Code != 200 || m == nil || m[1] == id {
		t.Fatalf("after delete the chat must not get stuck: %d %s", r.Code, r.Body)
	}
}

func TestAIChatHistorySkipsGuestsAndDocuments(t *testing.T) {
	ts, _ := newTestServer(t)
	g := newClient(t, ts)
	if r := chatIn(g, "вопрос про отпуск", ""); r.Code != 200 || convIDRe.MatchString(r.Body) {
		t.Fatalf("guest: %d %s", r.Code, r.Body)
	}
	if r := g.do("GET", "/ai/conversations", nil); r.Code != 401 {
		t.Fatalf("guest list: %d", r.Code)
	}

	c := newClient(t, ts)
	c.register()
	r := chat(c, "Что важно в этом договоре?", map[string]any{"templateSlug": "trudovoy-dogovor", "data": map[string]any{}})
	if r.Code != 200 || convIDRe.MatchString(r.Body) {
		t.Fatalf("document chat must not be stored: %d %s", r.Code, r.Body)
	}
}
