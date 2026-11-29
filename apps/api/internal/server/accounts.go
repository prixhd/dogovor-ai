package server

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/dogovor-ai/api/internal/auth"
	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/validate"
)

// Lifetimes of the links sent by email.
const (
	verifyTTL = 24 * time.Hour
	resetTTL  = time.Hour
)

const msgBadLink = "Ссылка недействительна или устарела. Запросите новую"

// newMailer builds the SMTP mailer. Without SMTP_HOST a real deployment
// (Secure cookies) refuses to start; locally mail is simply not sent.
func newMailer(cfg config.Config) (mail.Mailer, error) {
	if cfg.SMTPHost == "" {
		if cfg.CookieSecure {
			return nil, errors.New("SMTP_HOST is required: confirmation and password-reset emails cannot be sent")
		}
		return nil, nil
	}
	return mail.NewSMTP(mail.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom, TLS: cfg.SMTPTLS})
}

// send delivers an email; the address and text never reach the log.
func (s *Server) send(ctx context.Context, m mail.Message) error {
	if s.Mailer == nil {
		s.Log.Warn("email not sent: SMTP is not configured")
		return errors.New("mail not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.Mailer.Send(ctx, m); err != nil {
		s.Log.Error("email not sent", "err", err)
		return err
	}
	return nil
}

func (s *Server) link(path, token string) string {
	return strings.TrimRight(s.Cfg.AppURL, "/") + path + "?token=" + token
}

// sendVerification issues a confirmation link and emails it.
func (s *Server) sendVerification(ctx context.Context, u store.User) error {
	tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenVerify, verifyTTL)
	if err != nil {
		return err
	}
	return s.send(ctx, mail.Message{To: u.Email, Subject: "Подтвердите почту на договор.ai", Text: "Здравствуйте!\n\n" +
		"Чтобы подтвердить адрес и скачивать документы, откройте ссылку:\n" + s.link("/verify", tok) + "\n\n" +
		"Ссылка действует 24 часа. Если вы не регистрировались на договор.ai, просто удалите это письмо.\n"})
}

func (s *Server) resendVerification(w http.ResponseWriter, r *http.Request) {
	u := sessionFrom(r).User
	if u.EmailVerifiedAt != nil {
		httpx.Error(w, http.StatusConflict, "already_verified", "Почта уже подтверждена")
		return
	}
	if !s.limit(w, r, "verify-mail:"+u.ID.String(), 3, time.Hour) {
		return
	}
	if err := s.sendVerification(r.Context(), u); err != nil {
		httpx.Error(w, http.StatusServiceUnavailable, "mail_failed", "Не удалось отправить письмо. Попробуйте позже")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type tokenReq struct {
	Token    string `json:"token"`
	Password string `json:"password"`
}

func (s *Server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var req tokenReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if !s.limit(w, r, "token-ip:"+httpx.ClientIP(r, s.Cfg.TrustProxy), 30, 15*time.Minute) {
		return
	}
	u, err := s.Store.VerifyEmail(r.Context(), req.Token)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_token", msgBadLink)
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toPublic(u)})
}

type forgotReq struct {
	Email string `json:"email"`
}

// forgotPassword always answers the same way and sends the email in the
// background, so neither the answer nor its timing tells whether the address
// is registered.
func (s *Server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if validate.Email(strings.TrimSpace(req.Email)) != nil {
		// Says nothing about accounts: only that the address is malformed.
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте поля формы", "fields": map[string]string{"email": "Введите корректный адрес почты"}})
		return
	}
	ip := httpx.ClientIP(r, s.Cfg.TrustProxy)
	if !s.limit(w, r, "forgot-ip:"+ip, 10, time.Hour) || !s.limit(w, r, "forgot-email:"+store.NormalizeEmail(req.Email), 3, time.Hour) {
		return
	}
	go func(email string) {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		u, err := s.Store.UserByEmail(ctx, email)
		if err != nil || u.BlockedAt != nil {
			return
		}
		tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenReset, resetTTL)
		if err != nil {
			s.Log.Error("reset token", "err", err)
			return
		}
		_ = s.send(ctx, mail.Message{To: u.Email, Subject: "Сброс пароля на договор.ai", Text: "Здравствуйте!\n\n" +
			"Чтобы задать новый пароль, откройте ссылку:\n" + s.link("/reset", tok) + "\n\n" +
			"Ссылка действует 1 час. Если вы не просили сбросить пароль, ничего не делайте: старый пароль продолжит работать.\n"})
	}(req.Email)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req tokenReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if !s.limit(w, r, "token-ip:"+httpx.ClientIP(r, s.Cfg.TrustProxy), 30, 15*time.Minute) {
		return
	}
	if err := auth.CheckPasswordPolicy(req.Password); err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте поля формы", "fields": map[string]string{"password": capitalize(err.Error())}})
		return
	}
	hash, err := auth.HashPassword(req.Password)
	if err != nil {
		s.fail(w, err)
		return
	}
	if _, err := s.Store.ResetPassword(r.Context(), req.Token, hash); errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_token", msgBadLink)
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	s.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) logoutEverywhere(w http.ResponseWriter, r *http.Request) {
	if err := s.Store.DeleteUserSessions(r.Context(), sessionFrom(r).User.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

type deleteAccountReq struct {
	Password string `json:"password"`
	Email    string `json:"email"`
}

// deleteAccount removes the account with all its data after re-confirming
// who asks: the password, or the address for accounts without one (Yandex).
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var req deleteAccountReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	u := sessionFrom(r).User
	if isStaff(u.Role) {
		httpx.Error(w, http.StatusConflict, "staff", "Аккаунт сотрудника можно удалить после снятия роли в админке")
		return
	}
	if !s.limit(w, r, "delete-account:"+u.ID.String(), 5, 15*time.Minute) {
		return
	}
	if u.PasswordHash != nil {
		if !auth.VerifyPassword(*u.PasswordHash, req.Password) {
			httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Неверный пароль", "fields": map[string]string{"password": "Неверный пароль"}})
			return
		}
	} else if store.NormalizeEmail(req.Email) != u.Email {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Введите адрес своей почты", "fields": map[string]string{"email": "Адрес не совпадает с адресом аккаунта"}})
		return
	}
	// The entry keeps no address; its actor becomes empty with the account.
	if err := s.Store.AddAudit(r.Context(), u.ID, "user.delete", u.ID.String(), nil); err != nil {
		s.fail(w, err)
		return
	}
	if err := s.Store.DeleteAccount(r.Context(), u.ID); err != nil {
		s.fail(w, err)
		return
	}
	s.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

// requireVerified guards downloads: the address must be confirmed.
func requireVerified(w http.ResponseWriter, r *http.Request) bool {
	if sess := sessionFrom(r); sess != nil && sess.User.EmailVerifiedAt == nil {
		httpx.Error(w, http.StatusForbidden, "email_unverified", "Подтвердите почту, чтобы скачивать документы: ссылка в письме после регистрации")
		return false
	}
	return true
}

// RunCleanup removes stale sessions, email tokens and old quota counters
// now and then every hour, until ctx ends.
func (s *Server) RunCleanup(ctx context.Context) {
	for {
		if r, err := s.Store.Cleanup(ctx); err != nil {
			s.Log.Error("cleanup", "err", err)
		} else if r.Sessions+r.Tokens+r.Counters > 0 {
			s.Log.Info("cleanup", "sessions", r.Sessions, "tokens", r.Tokens, "counters", r.Counters)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
