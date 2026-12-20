package server

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// aiDraft drafts a whole document from a description (signed-in users): the
// result is saved as a template-less document and recorded in history.
func (s *Server) aiDraft(w http.ResponseWriter, r *http.Request) {
	owner := sessionFrom(r).User.ID
	generation, genErr := s.Store.HistoryGeneration(r.Context(), owner)
	if genErr != nil {
		s.fail(w, genErr)
		return
	}
	var req struct {
		privacyInput
		Description string `json:"description"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	desc := ai.PrepareUserText(req.Description, 1000)
	if desc == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Опишите, какой документ нужен")
		return
	}
	if ai.ObviouslyOffTopic(desc) || ai.OverrideAttempt(desc) {
		offTopic(w)
		return
	}
	approved, proceed := req.approve(w, []privacyPart{reviewPart("description", "Описание документа", desc, 1000)}, nil)
	if !proceed {
		return
	}
	desc = approved["description"]
	if desc == "" {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Опишите документ")
		return
	}
	if ai.ObviouslyOffTopic(desc) || ai.OverrideAttempt(desc) {
		offTopic(w)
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
Стили: title, subtitle, heading (раздел), clause (пункт раздела), para (абзац без номера), cols (ровно 2 колонки, для реквизитов и подписей). Номера разделов и пунктов не пиши ни в heading, ни в clause: они проставятся сами. От 8 до 60 блоков.
НДС упоминай, только если продавец, исполнитель или арендодатель — организация или ИП; между физическими лицами НДС нет.

<norms>
` + ai.Format(norms) + `</norms>`

	ctx, cancel := context.WithTimeout(r.Context(), 120*time.Second)
	defer cancel()
	// A rare answer not in the format is asked once more: one question is
	// taken for the document, however many calls it needed.
	var raw, title string
	var blocks []tmpl.Block
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		start := time.Now()
		var usage ai.Usage
		raw, usage, err = ai.Complete(ctx, s.aiProvider(), ai.Request{
			Task: ai.TaskDraft, System: sys, MaxTokens: 3500,
			Messages: []ai.Message{{Role: "user", Content: ai.DraftPrompt + " " + desc}},
		})
		s.logAI(ai.TaskDraft, start, usage, q, err)
		if err != nil {
			refund()
			aiFailed(w, err)
			return
		}
		if ai.IsOffTopicReply(raw) {
			offTopic(w)
			return
		}
		if title, blocks, err = ai.ParseDraft(raw); err == nil {
			break
		}
	}
	if err != nil {
		refund()
		httpx.Error(w, http.StatusBadGateway, "ai_bad_output", "ИИ вернул ответ в неверном формате. Попробуйте описать документ иначе")
		return
	}

	body, _ := json.Marshal(blocks)
	// The generation is paid for: save even if the client has gone away.
	ctxSave, cancelSave := detached(r)
	defer cancelSave()
	doc, err := s.Store.CreateAIDocument(ctxSave, owner, title, body)
	if err != nil {
		refund()
		s.fail(w, err)
		return
	}
	cites := s.AI.Knowledge.Citations(raw)
	cj, _ := json.Marshal(cites)
	convID, err := s.Store.SaveAITurn(ctxSave, owner, nil, "draft", convTitle(title), &doc.ID, store.AITurn{Generation: generation,
		Question:  desc,
		Answer:    "Составил документ «" + title + "». Он сохранён в кабинете: проверьте условия и при необходимости доработайте их с ИИ.",
		Citations: cj,
	})
	if err != nil {
		s.Log.Error("save draft history", "err", err)
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"document": doc, "citations": cites, "conversationId": savedConversationID(convID), "remaining": s.remaining(r.Context(), q), "limit": q.limit})
}
