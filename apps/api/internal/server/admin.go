package server

import (
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/ai"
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
					if sess.User.Role != role {
						continue
					}
					// Staff reach the admin area only after confirming the
					// second factor in this session (any sign-in path).
					if !mfaFreshIn(sess) {
						w.Header().Set("Cache-Control", "no-store")
						httpx.JSON(w, http.StatusForbidden, map[string]any{
							"error": "mfa_required", "message": "Подтвердите вход кодом из приложения", "enrolled": sess.MFAEnrolled,
						})
						return
					}
					next.ServeHTTP(w, r)
					return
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
	return min(p, 1_000_000)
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
	var role *store.Role
	if req.Role != nil {
		rv := store.Role(*req.Role)
		role = &rv
	}
	before, _ := s.Store.UserByID(r.Context(), id)
	cur, err := s.Store.AdminUpdateUser(r.Context(), actor.ID, id, role, req.Blocked)
	if s.storeErr(w, err, "Пользователь не найден") {
		return
	}
	if role != nil && before.Role != cur.Role {
		go s.securityNotice("роль изменена: "+string(before.Role)+" → "+string(cur.Role), id)
	}
	if req.Blocked != nil && *req.Blocked && before.BlockedAt == nil {
		go s.securityNotice("аккаунт заблокирован администратором", id)
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": cur})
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
	month, err := s.Store.BudgetMonth(r.Context(), time.Now())
	if err != nil {
		s.fail(w, err)
		return
	}
	fb, err := s.Store.AIFeedbackStats(r.Context(), time.Now().AddDate(0, 0, -days))
	if err != nil {
		s.fail(w, err)
		return
	}
	pilot, err := s.Store.PilotStats(r.Context(), days)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, http.StatusOK, map[string]any{"totals": st.Totals, "days": st.Days, "aiFeedback": fb, "pilot": pilot, "aiMonth": map[string]any{
		"requests": month.Requests, "tokens": month.Tokens(), "costRub": float64(month.CostKopecks) / 100,
		"invalidSetting": s.Cfg.AIBudgetInvalid,
		"activeTokens":   month.ActiveTokens, "activeRub": float64(month.ActiveCost) / 100,
		"pendingCount": month.PendingCount, "pendingTokens": month.PendingTokens, "pendingRub": float64(month.PendingCost) / 100,
		"budgetRub": s.Cfg.AIMonthlyBudgetRub, "tokenLimit": s.Cfg.AIMonthlyTokenLimit, "priceRubPer1K": s.Cfg.AIPriceRubPer1K, "provider": s.AI.Provider.Name(), "model": ai.ModelOf(s.AI.Provider),
	}})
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
