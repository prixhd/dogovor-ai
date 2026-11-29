package server

import (
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
)

func (s *Server) convID(w http.ResponseWriter, r *http.Request) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Диалог не найден")
		return uuid.Nil, false
	}
	return id, true
}

func (s *Server) listConversations(w http.ResponseWriter, r *http.Request) {
	list, err := s.Store.ListConversations(r.Context(), sessionFrom(r).User.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"conversations": list})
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
	httpx.JSON(w, http.StatusOK, map[string]any{"conversation": c, "messages": msgs})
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
