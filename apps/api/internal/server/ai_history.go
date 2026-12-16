package server

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

// chatMessage is a saved chat turn with the duty card shown under it.
type chatMessage struct {
	store.AIMessage
	Duty map[string]any `json:"duty,omitempty"`
}

// withDutyCards puts the duty card back under the answers that had one: the
// card saved with the answer, or, for answers saved before cards were kept,
// the same parse of the user's turns up to that answer by the current rates
// (questions are stored masked, as the chat saw them); none without rates.
func withDutyCards(msgs []store.AIMessage, rates *store.DutyRatesState) []chatMessage {
	out := make([]chatMessage, len(msgs))
	var turns []ai.Message
	for i, m := range msgs {
		out[i] = chatMessage{AIMessage: m}
		if m.Role == "user" {
			turns = append(turns, ai.Message{Role: "user", Content: m.Content})
			continue
		}
		if m.DutySaved {
			if len(m.Duty) > 0 {
				_ = json.Unmarshal(m.Duty, &out[i].Duty)
			}
			continue
		}
		if rates != nil && i > 0 && msgs[i-1].Role == "user" {
			_, out[i].Duty = dutyForChat(turns, *rates)
		}
	}
	return out
}

func (s *Server) convID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Диалог не найден")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	ctx, owner := r.Context(), sessionFrom(r).User.ID
	params := r.URL.Query()
	paged := params.Has("page") || params.Has("pageSize")
	page, size := 1, 100
	var total int
	if paged {
		page, size = pageParam(r), listPageSize(r)
		var err error
		total, err = s.Store.CountConversations(ctx, owner)
		if err != nil {
			s.fail(w, err)
			return
		}
	}
	list, err := s.Store.ListConversations(ctx, owner, size, (page-1)*size)
	if err != nil {
		s.fail(w, err)
		return
	}
	if list == nil {
		list = []store.Conversation{}
	}
	out := map[string]any{"conversations": list}
	if paged {
		out["total"], out["page"], out["pageSize"] = total, page, size
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, out)
}

func (s *Server) getConversation(w http.ResponseWriter, r *http.Request) {
	id, ok := s.convID(w, r)
	if !ok {
		return
	}
	c, msgs, err := s.Store.GetConversation(r.Context(), sessionFrom(r).User.ID, id)
	if s.storeErr(w, err, "Диалог не найден") {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	if c.Kind != "chat" {
		httpx.JSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": msgs})
		return
	}
	// Answers saved before cards were kept get theirs recounted; without
	// the rates (a database error) they are shown without one.
	var rates *store.DutyRatesState
	if st, err := s.Store.GetDutyRates(r.Context()); err != nil {
		s.Log.Error("ai history: duty rates", "err", err)
	} else {
		rates = &st
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": withDutyCards(msgs, rates)})
}

func (s *Server) deleteConversation(w http.ResponseWriter, r *http.Request) {
	id, ok := s.convID(w, r)
	if !ok {
		return
	}
	if s.storeErr(w, s.Store.DeleteConversation(r.Context(), sessionFrom(r).User.ID, id), "Диалог не найден") {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// convTitle is the first line of the question, at most 80 characters.
func convTitle(q string) string {
	q, _, _ = strings.Cut(strings.TrimSpace(q), "\n")
	r := []rune(strings.TrimSpace(q))
	if len(r) > 80 {
		return string(r[:79]) + "…"
	}
	return q
}
