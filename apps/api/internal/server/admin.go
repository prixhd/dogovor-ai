package server

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

const adminPageSize = 50

// requireRole answers 404 (not 403) to everyone without one of the roles,
// so the admin area cannot be discovered.
func requireRole(roles ...store.Role) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if sess := sessionFrom(r); sess != nil {
				for _, role := range roles {
					if sess.User.Role == role {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			httpx.Error(w, http.StatusNotFound, "not_found", "Страница не найдена")
		})
	}
}

func pageParam(r *http.Request) int {
	p, err := strconv.Atoi(r.URL.Query().Get("page"))
	if err != nil || p < 1 {
		return 1
	}
	return p
}

func (s *Server) adminListUsers(w http.ResponseWriter, r *http.Request) {
	page := pageParam(r)
	users, total, err := s.Store.ListUsers(r.Context(), r.URL.Query().Get("q"), adminPageSize, (page-1)*adminPageSize)
	if err != nil {
		s.fail(w, err)
		return
	}
	if users == nil {
		users = []store.UserRow{}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"users": users, "total": total, "page": page, "pageSize": adminPageSize})
}

type adminUserPatch struct {
	Role    *string `json:"role"`
	Blocked *bool   `json:"blocked"`
}

func (s *Server) adminUpdateUser(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "Пользователь не найден")
		return
	}
	var req adminUserPatch
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	actor := sessionFrom(r).User
	if req.Role != nil && !store.ValidRole(*req.Role) {
		httpx.Error(w, http.StatusBadRequest, "bad_role", "Неизвестная роль")
		return
	}
	if id == actor.ID && req.Role != nil && store.Role(*req.Role) != actor.Role {
		httpx.Error(w, http.StatusBadRequest, "self_role", "Нельзя изменить собственную роль")
		return
	}
	if id == actor.ID && req.Blocked != nil && *req.Blocked {
		httpx.Error(w, http.StatusBadRequest, "self_block", "Нельзя заблокировать себя")
		return
	}
	cur, err := s.Store.UserByID(r.Context(), id)
	if s.storeErr(w, err, "Пользователь не найден") {
		return
	}
	ctx := r.Context()
	if req.Role != nil && store.Role(*req.Role) != cur.Role {
		from := cur.Role
		if cur, err = s.Store.SetRole(ctx, id, store.Role(*req.Role)); s.storeErr(w, err, "Пользователь не найден") {
			return
		}
		s.audit(r, "user.role", id.String(), map[string]any{"from": string(from), "to": *req.Role})
	}
	if req.Blocked != nil && *req.Blocked != (cur.BlockedAt != nil) {
		if cur, err = s.Store.SetBlocked(ctx, id, *req.Blocked); s.storeErr(w, err, "Пользователь не найден") {
			return
		}
		action := "user.unblock"
		if *req.Blocked {
			action = "user.block"
		}
		s.audit(r, action, id.String(), nil)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": cur})
}

// audit records an admin action; failures are logged, never shown.
func (s *Server) audit(r *http.Request, action, target string, details map[string]any) {
	if err := s.Store.AddAudit(r.Context(), sessionFrom(r).User.ID, action, target, details); err != nil {
		s.Log.Error("audit", "err", err, "action", action)
	}
}

func (s *Server) adminStats(w http.ResponseWriter, r *http.Request) {
	days := 30
	if v := r.URL.Query().Get("days"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 365 {
			httpx.Error(w, http.StatusBadRequest, "bad_days", "Период: от 1 до 365 дней")
			return
		}
		days = n
	}
	st, err := s.Store.Stats(r.Context(), days)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, st)
}

func (s *Server) adminAudit(w http.ResponseWriter, r *http.Request) {
	entries, err := s.Store.ListAudit(r.Context(), adminPageSize, (pageParam(r)-1)*adminPageSize)
	if err != nil {
		s.fail(w, err)
		return
	}
	if entries == nil {
		entries = []store.AuditEntry{}
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"entries": entries})
}
