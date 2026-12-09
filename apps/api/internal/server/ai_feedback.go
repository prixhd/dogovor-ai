package server

import (
	"net/http"
	"time"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

var feedbackReasons = map[string]bool{"": true, "wrong": true, "no_norms": true, "refused": true, "unclear": true, "other": true}

// aiFeedback stores a rating of an AI chat answer (guests too). Nothing that
// identifies a person or repeats the dialogue is kept: the reason comes from
// a fixed list and only articles known to the norms base are recorded.
func (s *Server) aiFeedback(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Task      string   `json:"task"`
		Rating    int      `json:"rating"`
		Reason    string   `json:"reason"`
		Citations []string `json:"citations"`
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if req.Task == "" {
		req.Task = "chat"
	}
	if req.Task != "chat" || (req.Rating != 1 && req.Rating != -1) || !feedbackReasons[req.Reason] || (req.Rating == 1 && req.Reason != "") {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректная оценка")
		return
	}
	if !s.limit(w, r, "ai-feedback:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 30, time.Hour) {
		return
	}
	norms := []string{}
	seen := map[string]bool{}
	for _, ref := range req.Citations {
		if len(norms) == 5 || len(ref) > 60 || seen[ref] {
			continue
		}
		for _, c := range s.AI.Knowledge.Citations(ref) {
			if c.Verified && c.Ref == ref {
				norms, seen[ref] = append(norms, ref), true
				break
			}
		}
	}
	if err := s.Store.AddAIFeedback(r.Context(), store.AIFeedback{Task: req.Task, Rating: req.Rating, Reason: req.Reason, Norms: norms}); err != nil {
		s.fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
