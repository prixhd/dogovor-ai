package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/httpx"
)

// aiDraft drafts a whole document from a description (signed-in users): the
// result is saved as a template-less document and recorded in history.
func (s *Server) aiDraft(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Description string `json:"description"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	desc := ai.MaskPII(ai.SanitizeUserText(req.Description, 1000))
	if desc == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Опишите, какой документ нужен")
		return
	}
	q := s.quotaFor(w, r)
	refund, ok := s.takeAI(w, r, q)
	if !ok {
		return
	}
	norms := s.AI.Knowledge.Search(desc, 6)
	sys := baseRules + `

Задача: составить документ по описанию пользователя по российскому праву. Пиши условия законно и сбалансированно, без выдуманных реквизитов: на месте неизвестных данных ставь «__________».
Ссылки на статьи — только из <norms>; если подходящей нормы нет, не ссылайся.
Ответь ТОЛЬКО JSON без пояснений вокруг, в формате:
` + ai.DraftFormat + `
Стили: title, subtitle, heading (раздел), clause (пункт раздела), para (абзац без номера), cols (ровно 2 колонки, для реквизитов и подписей). Номера пунктов не пиши: они проставятся сами. От 8 до 60 блоков.

<norms>
` + ai.Format(norms) + `</norms>`

	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	raw, usage, err := ai.Complete(ctx, s.AI.Provider, ai.Request{
		Task: ai.TaskDraft, System: sys, MaxTokens: 3500,
		Messages: []ai.Message{{Role: "user", Content: "Описание документа: " + desc}},
	})
	s.logAI(ai.TaskDraft, start, usage, q, err)
	if err != nil {
		refund()
		httpx.Error(w, http.StatusBadGateway, "ai_error", "ИИ сейчас недоступен. Попробуйте позже")
		return
	}
	title, blocks, err := ai.ParseDraft(raw)
	if err != nil {
		refund()
		httpx.Error(w, http.StatusBadGateway, "ai_bad_output", "ИИ вернул ответ в неверном формате. Попробуйте описать документ иначе")
		return
	}
	owner := sessionFrom(r).User.ID
	body, _ := json.Marshal(blocks)
	doc, err := s.Store.CreateAIDocument(r.Context(), owner, title, body)
	if err != nil {
		s.fail(w, err)
		return
	}
	cites := s.AI.Knowledge.Citations(raw)
	convID, err := s.saveDraftTurn(r.Context(), owner, doc.ID, title, desc, cites)
	if err != nil {
		s.Log.Error("save draft history", "err", err)
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"document": doc, "citations": cites, "conversationId": convID, "remaining": s.remaining(r.Context(), q), "limit": q.limit})
}

func (s *Server) saveDraftTurn(ctx context.Context, owner, docID uuid.UUID, title, desc string, cites any) (string, error) {
	c, err := s.Store.CreateConversation(ctx, owner, "draft", convTitle(title), &docID)
	if err != nil {
		return "", err
	}
	cj, _ := json.Marshal(cites)
	if err := s.Store.AddAIMessage(ctx, owner, c.ID, "user", desc, nil); err != nil {
		return "", err
	}
	if err := s.Store.AddAIMessage(ctx, owner, c.ID, "assistant", "Составил документ «"+title+"». Он сохранён в кабинете: проверьте условия и при необходимости доработайте их с ИИ.", cj); err != nil {
		return "", err
	}
	return c.ID.String(), nil
}
