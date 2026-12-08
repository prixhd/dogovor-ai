package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

// The help widget's second question: what the request is about.
var supportCategories = map[string]map[string]string{
	store.TopicLawyer:  {"draft": "Составить документ", "review": "Проверить документ", "court": "Судебные документы", "other": "Другое"},
	store.TopicSupport: {"login": "Не могу войти", "document": "Ошибка в документе", "billing": "Оплата и тарифы", "other": "Другое"},
}

const (
	supportMessageMin    = 10
	supportGuestPerEmail = 3 // a day
	supportUserPerDay    = 5
)

// guestSubject is the daily counter of a guest address: a hash, so the
// counter never holds the address.
func guestSubject(email string) string {
	sum := sha256.Sum256([]byte(email))
	return "support-email:" + hex.EncodeToString(sum[:])
}

// supportConfig tells the site whether to show the help widget.
func (s *Server) supportConfig(w http.ResponseWriter, r *http.Request) {
	httpx.JSON(w, http.StatusOK, map[string]any{"enabled": s.supportEnabled()})
}

// supportCreate takes a request from the help widget: guests may write to
// support (with an email for the reply), signed-in users to support or the
// lawyer. Nothing here carries a document.
func (s *Server) supportCreate(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Topic        string     `json:"topic"`
		Category     string     `json:"category"`
		Message      string     `json:"message"`
		Email        string     `json:"email"`
		Website      string     `json:"website"` // honeypot: people never see it
		DocumentID   *uuid.UUID `json:"documentId"`
		CaptchaToken string     `json:"captchaToken"` // guests only
	}
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if req.Website != "" { // a bot: look like success, keep nothing
		httpx.JSON(w, http.StatusCreated, map[string]any{"sent": true})
		return
	}
	if s.supportOff(w) {
		return
	}
	sess := sessionFrom(r)
	if req.Topic == store.TopicLawyer && sess == nil {
		httpx.Error(w, http.StatusUnauthorized, "login_required", "Войдите, чтобы написать юристу")
		return
	}
	label, ok := supportCategories[req.Topic][req.Category]
	if !ok || req.DocumentID != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	msg, err := cleanMessage(req.Message)
	if err != nil || utf8.RuneCountInString(msg) < supportMessageMin {
		httpx.Error(w, http.StatusBadRequest, "bad_message", "Напишите вопрос: от 10 до 2000 символов")
		return
	}
	title := "Поддержка: " + label
	if req.Topic == store.TopicLawyer {
		title = "Вопрос юристу: " + label
	}
	ctx := r.Context()
	in := store.SupportInput{Topic: req.Topic, Category: req.Category, Title: title, Message: msg}
	var subject, kind string
	if sess != nil {
		in.Owner = &sess.User.ID
		subject, kind = sess.User.ID.String(), "support-request"
		limit := supportUserPerDay
		if req.Topic == store.TopicLawyer {
			kind, limit = "lawyer-request", lawyerRequestsPerDay
		}
		if !s.takeSupport(w, ctx, subject, kind, limit) {
			return
		}
	} else {
		email := strings.ToLower(strings.TrimSpace(req.Email))
		if !validEmail(email) {
			httpx.Error(w, http.StatusBadRequest, "bad_email", "Укажите почту для ответа")
			return
		}
		if !s.limit(w, r, "support-ip:"+httpx.ClientIP(r, s.Cfg.ProxyHops), max(s.Cfg.SupportGuestPerHour, 1), time.Hour) {
			return
		}
		if !s.checkCaptcha(w, r, req.CaptchaToken) {
			return
		}
		subject, kind = guestSubject(email), "support-request"
		if !s.takeSupport(w, ctx, subject, kind, supportGuestPerEmail) {
			return
		}
		in.GuestEmail = email
	}
	created, err := s.Store.CreateSupportRequest(ctx, in)
	if err != nil {
		_ = s.Store.RefundDaily(context.WithoutCancel(ctx), subject, kind)
		s.fail(w, err)
		return
	}
	s.notifyStaff(req.Topic, created.ID, true)
	if sess == nil {
		httpx.JSON(w, http.StatusCreated, map[string]any{"sent": true})
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"request": created})
}

// takeSupport takes one request from a daily counter; false: the answer is written.
func (s *Server) takeSupport(w http.ResponseWriter, ctx context.Context, subject, kind string, limit int) bool {
	if _, ok, err := s.Store.TakeDaily(ctx, subject, kind, limit); err != nil {
		s.fail(w, err)
		return false
	} else if !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Сегодня отправлено слишком много обращений. Попробуйте завтра или продолжите переписку в уже отправленных")
		return false
	}
	return true
}
