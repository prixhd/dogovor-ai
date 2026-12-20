package server

import (
	"context"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"net/http"
	"os"
	"time"
)

func savedConversationID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}
func retentionActive() bool { return os.Getenv("RETENTION_APPLY") == "true" }
func (s *Server) runRetention(ctx context.Context) {
	apply := retentionActive()
	r, err := s.Store.Retention(ctx, apply)
	if err != nil {
		s.Log.Error("retention failed")
		return
	}
	s.Log.Info("retention", "apply", apply, "counts", r)
	if apply && r.Warnings > 0 {
		err = s.Store.WarnWaiting(ctx, func(to string) error {
			return s.send(ctx, mail.Message{To: to, Subject: "договор.ai — закрытие обращения", Text: "Ваше обращение ожидает ответа. Через семь дней оно будет закрыто. Если вопрос актуален, напишите в обращении или свяжитесь с поддержкой через сайт."})
		})
		if err != nil {
			s.Log.Error("request warning failed")
		}
	}
}

func (s *Server) privacyDone(w http.ResponseWriter, err error) {
	if !s.storeErr(w, err, "Запись не найдена") {
		w.WriteHeader(http.StatusNoContent)
	}
}
func (s *Server) getPrivacy(w http.ResponseWriter, r *http.Request) {
	ctx, se := r.Context(), sessionFrom(r)
	var days int
	if err := s.Store.DB.QueryRow(ctx, "SELECT history_days FROM users WHERE id=$1", se.User.ID).Scan(&days); err != nil {
		s.fail(w, err)
		return
	}
	rows, err := s.Store.DB.Query(ctx, `SELECT public_id::text AS id,token_hash=$2 AS "current",last_seen_at AS "lastSeen",expires_at AS "expiresAt" FROM sessions WHERE user_id=$1 AND expires_at>now() ORDER BY last_seen_at DESC`, se.User.ID, se.TokenHash)
	if err != nil {
		s.fail(w, err)
		return
	}
	sessions, err := pgx.CollectRows(rows, pgx.RowToMap)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	httpx.JSON(w, 200, map[string]any{"historyDays": days, "retentionActive": retentionActive(), "sessions": sessions})
}
func (s *Server) setPrivacy(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Days *int `json:"historyDays"`
	}
	if httpx.Decode(w, r, &in) != nil || in.Days == nil || (*in.Days != 0 && *in.Days != 30 && *in.Days != 90 && *in.Days != 180) {
		httpx.Error(w, 400, "bad_request", "Выберите срок хранения")
		return
	}
	_, err := s.Store.DB.Exec(r.Context(), "UPDATE users SET history_generation=history_generation+CASE WHEN $2=0 THEN 1 ELSE 0 END,previous_days=CASE WHEN history_days>0 THEN history_days ELSE previous_days END,history_days=$2 WHERE id=$1", sessionFrom(r).User.ID, *in.Days)
	s.privacyDone(w, err)
}
func (s *Server) clearHistory(w http.ResponseWriter, r *http.Request) {
	err := s.Store.ClearHistory(r.Context(), sessionFrom(r).User.ID)
	s.privacyDone(w, err)
}
func (s *Server) clearDrafts(w http.ResponseWriter, r *http.Request) {
	s.privacyDone(w, s.Store.ClearDrafts(r.Context(), sessionFrom(r).User.ID))
}
func (s *Server) revokeSession(w http.ResponseWriter, r *http.Request) {
	id, ok := s.docID(w, r)
	if !ok {
		return
	}
	se := sessionFrom(r)
	tag, err := s.Store.DB.Exec(r.Context(), "DELETE FROM sessions WHERE user_id=$1 AND public_id=$2 AND token_hash<>$3", se.User.ID, id, se.TokenHash)
	if err == nil && tag.RowsAffected() == 0 {
		err = store.ErrNotFound
	}
	s.privacyDone(w, err)
}
func (s *Server) documentLinks(w http.ResponseWriter, r *http.Request) {
	id, ok := s.docID(w, r)
	if !ok {
		return
	}
	var n int
	err := s.Store.DB.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM lawyer_requests WHERE user_id=$1 AND document_id=$2) FROM documents WHERE owner_id=$1 AND id=$2`, sessionFrom(r).User.ID, id).Scan(&n)
	if err == pgx.ErrNoRows {
		err = store.ErrNotFound
	}
	if !s.storeErr(w, err, "Документ не найден") {
		httpx.JSON(w, 200, map[string]int{"requests": n})
	}
}
func (s *Server) keepCheck(w http.ResponseWriter, r *http.Request) {
	id, ok := s.docID(w, r)
	if !ok {
		return
	}
	tag, err := s.Store.DB.Exec(r.Context(), "UPDATE documents SET permanent=true WHERE owner_id=$1 AND id=$2 AND (findings_enc IS NOT NULL OR check_findings IS NOT NULL)", sessionFrom(r).User.ID, id)
	if err == nil && tag.RowsAffected() == 0 {
		err = store.ErrNotFound
	}
	s.privacyDone(w, err)
}

func (s *Server) eraseStart(w http.ResponseWriter, r *http.Request) {
	var in forgotReq
	if httpx.Decode(w, r, &in) != nil || !validEmail(in.Email) {
		httpx.Error(w, 400, "bad_request", "Проверьте почту")
		return
	}
	if !s.limit(w, r, "erase-ip:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 10, time.Hour) || !s.checkCaptcha(w, r, in.CaptchaToken) || !s.limit(w, r, "erase-email:"+emailKey(in.Email), 3, time.Hour) {
		return
	}
	token, err := s.Store.ErasureToken(r.Context(), in.Email)
	if err == nil {
		err = s.send(r.Context(), mail.Message{To: store.NormalizeEmail(in.Email), Subject: "Удаление гостевых обращений на договор.ai", Text: "Код для удаления всех ваших гостевых обращений и переписки на сайте действует 30 минут. Никому его не передавайте. Если не запрашивали удаление, проигнорируйте письмо.\n\n" + token})
	}
	if err != nil {
		httpx.Error(w, 503, "mail", "Не удалось отправить письмо")
		return
	}
	w.WriteHeader(204)
}
func (s *Server) eraseConfirm(w http.ResponseWriter, r *http.Request) {
	if !s.limit(w, r, "erase-confirm:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 30, time.Hour) {
		return
	}
	var in struct {
		Token string `json:"token"`
	}
	if httpx.Decode(w, r, &in) != nil || in.Token == "" {
		httpx.Error(w, 400, "bad_request", "Введите код")
		return
	}
	s.privacyDone(w, s.Store.EraseGuest(r.Context(), in.Token))
}

func (s *Server) exportPrivacy(w http.ResponseWriter, r *http.Request) {
	u := sessionFrom(r).User
	if !s.limit(w, r, "privacy-export:"+u.ID.String(), 3, time.Hour) {
		return
	}
	data, err := s.Store.ExportAccount(r.Context(), u)
	if err != nil {
		s.fail(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Disposition", `attachment; filename="dogovor-data.json"`)
	httpx.JSON(w, 200, data)
}
