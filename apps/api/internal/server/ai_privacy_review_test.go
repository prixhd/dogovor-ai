package server

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/google/uuid"
)

type preparedReview struct {
	PrivacyPreview bool `json:"privacyPreview"`
	Parts          []struct {
		Key   string `json:"key"`
		Label string `json:"label"`
		Text  string `json:"text"`
	} `json:"parts"`
}

func TestAIPrivacyReviewDoesNotCallOrChargeAndHonorsEdits(t *testing.T) {
	p := &capture{}
	ts, s := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	c.register()
	var me struct{ User struct{ ID uuid.UUID } }
	c.do("GET", "/auth/me", nil).JSON(t, &me)
	before, _ := s.Store.UsedDaily(context.Background(), me.User.ID.String(), "ai")
	original := "Уточни срок возврата займа. Курьер Листомир Черновиков."
	body := map[string]any{"messages": []ai.Message{{Role: "user", Content: original}}}
	denied := c.doRaw("POST", "/ai/chat", body)
	if denied.Code != 409 {
		t.Fatalf("missing confirmation: %d %s", denied.Code, denied.Body)
	}
	body["privacyPreview"] = true
	preview := c.do("POST", "/ai/chat", body)
	var prepared preparedReview
	preview.JSON(t, &prepared)
	if preview.Code != 200 || !prepared.PrivacyPreview || len(prepared.Parts) == 0 {
		t.Fatalf("preview: %d %s", preview.Code, preview.Body)
	}
	if p.last.Task != "" {
		t.Fatal("preview or rejection called provider")
	}
	after, _ := s.Store.UsedDaily(context.Background(), me.User.ID.String(), "ai")
	if after != before {
		t.Fatalf("preview charged quota: %d -> %d", before, after)
	}
	prepared.Parts[0].Text = "Уточни срок возврата займа без досрочного требования."
	delete(body, "privacyPreview")
	body["privacyReview"] = map[string]any{"confirmed": true, "parts": prepared.Parts}
	response := c.do("POST", "/ai/chat", body)
	if response.Code != 200 {
		t.Fatalf("confirmed: %d %s", response.Code, response.Body)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	raw, _ := json.Marshal(p.last)
	if strings.Contains(string(raw), "Листомир") || !strings.Contains(string(raw), "без досрочного требования") {
		t.Fatalf("review edits not respected: %s", raw)
	}
}

func TestAIPrivacyFilePreviewDoesNotCreateDocument(t *testing.T) {
	p := &capture{}
	ts, s := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	c.register()
	var me struct{ User struct{ ID uuid.UUID } }
	c.do("GET", "/auth/me", nil).JSON(t, &me)
	before, _ := s.Store.ListDocuments(context.Background(), me.User.ID)
	data := []byte("Договор займа\n" + strings.Repeat("Срок возврата займа 18 июня 2031 года. Сумма 48620 рублей. ", 6))
	denied := c.uploadReview("review.txt", data, "", "")
	if denied.Code != 409 {
		t.Fatalf("missing file approval: %d %s", denied.Code, denied.Body)
	}
	preview := c.uploadReview("review.txt", data, "privacyPreview", "true")
	var prepared preparedReview
	preview.JSON(t, &prepared)
	if preview.Code != 200 || !prepared.PrivacyPreview || len(prepared.Parts) < 2 {
		t.Fatalf("file preview: %d %s", preview.Code, preview.Body)
	}
	after, _ := s.Store.ListDocuments(context.Background(), me.User.ID)
	if len(before) != len(after) || p.last.Task != "" {
		t.Fatal("cancelled file preview created a document or called provider")
	}
}

func TestAIPrivacyExtractionWithoutResidualStaysLocal(t *testing.T) {
	p := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	var before, after struct {
		Remaining int `json:"remaining"`
	}
	c.do("GET", "/ai/quota", nil).JSON(t, &before)
	result := c.do("POST", "/ai/extract", map[string]any{"templateSlug": "trudovoy-dogovor", "role": "employer", "text": "ООО «Ромашка», ИНН 7707083893. Сумма 48620 рублей до 18.06.2031."})
	if result.Code != 200 {
		t.Fatalf("local extraction: %d %s", result.Code, result.Body)
	}
	var output struct{ Fields map[string]string }
	result.JSON(t, &output)
	if output.Fields["employer.inn"] != "7707083893" {
		t.Fatalf("local identifier missing: %v", output.Fields)
	}
	c.do("GET", "/ai/quota", nil).JSON(t, &after)
	if p.last.Task != "" || before.Remaining != after.Remaining {
		t.Fatal("local extraction called provider or charged quota")
	}
}

func TestPrivacyKnownINNDoesNotEraseEqualContractAmount(t *testing.T) {
	p := &capture{}
	ts, _ := newTestServer(t, func(s *Server) { s.AI.Provider = p })
	c := newClient(t, ts)
	response := c.do("POST", "/ai/chat", map[string]any{
		"document": map[string]any{"templateSlug": "trudovoy-dogovor", "data": map[string]any{"employer.inn": "7707083893"}},
		"messages": []ai.Message{{Role: "user", Content: "Сумма 7707083893 рублей, ИНН 7707083893. Какие условия включить в договор?"}},
	})
	if response.Code != 200 {
		t.Fatalf("chat: %d %s", response.Code, response.Body)
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	last := p.last.Messages[len(p.last.Messages)-1].Content
	if !strings.Contains(last, "Сумма 7707083893 рублей") || strings.Contains(last, "ИНН 7707083893") {
		t.Fatalf("amount and identifier confused: %s", last)
	}
}
