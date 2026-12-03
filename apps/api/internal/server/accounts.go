package server

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"net/textproto"
	"strconv"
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

// reauthWindow: deleting an account without a password needs a sign-in
// this recent.
const reauthWindow = 10 * time.Minute

// selfResetAllowed: staff without an enrolled second factor cannot reset
// their password by email — whoever reads their mailbox could otherwise set
// a password and enrol their own authenticator. An administrator helps them.
func (s *Server) selfResetAllowed(ctx context.Context, u store.User) bool {
	if !isStaff(u.Role) {
		return true
	}
	m, err := s.Store.MFAByUser(ctx, u.ID)
	return err == nil && m.EnabledAt != nil
}

// validEmail accepts plain ASCII addresses: confirmation mail to addresses
// with non-Latin parts (e.g. .рф) cannot be delivered yet.
func validEmail(e string) bool {
	e = strings.TrimSpace(e)
	for _, c := range e {
		if c > 127 {
			return false
		}
	}
	return validate.Email(e) == nil && len(e) <= 254
}

// emailKey is the rate-limit key part for an address: a hash, so the
// counters table holds no addresses.
func emailKey(e string) string {
	h := sha256.Sum256([]byte(store.NormalizeEmail(e)))
	return hex.EncodeToString(h[:12])
}

// newMailer builds the SMTP mailer. Without SMTP_HOST a real deployment
// (Secure cookies) refuses to start; locally mail is simply not sent.
func newMailer(cfg config.Config) (mail.Mailer, error) {
	if cfg.SMTPHost == "" {
		if cfg.CookieSecure {
			return nil, errors.New("SMTP_HOST is required: confirmation and password-reset emails cannot be sent")
		}
		return nil, nil
	}
	if cfg.CookieSecure && cfg.SMTPTLS == "none" && !localMailHost(cfg.SMTPHost) {
		return nil, errors.New("SMTP_TLS=none is for the local Mailpit only; use starttls or tls")
	}
	return mail.NewSMTP(mail.Config{Host: cfg.SMTPHost, Port: cfg.SMTPPort, User: cfg.SMTPUser, Password: cfg.SMTPPassword, From: cfg.SMTPFrom, TLS: cfg.SMTPTLS})
}

// localMailHost: plaintext SMTP stays on this machine (Mailpit in a local
// production test), so it is allowed even with Secure cookies.
func localMailHost(h string) bool {
	switch h {
	case "localhost", "127.0.0.1", "::1", "mailpit", "host.docker.internal":
		return true
	}
	return false
}

// Background emails go through a queue served by a few senders: a burst of
// registrations waits a few seconds instead of losing emails, while the
// number of SMTP connections and the memory stay bounded (a flood of
// «forgot password» requests is limited per address and per IP before it
// gets here). Only a full queue drops an email.
const (
	mailSenders = 8
	mailQueue   = 1000
)

type mailJob func(ctx context.Context) (mail.Message, bool)

// sendLater queues an email so the request does not wait for SMTP.
func (s *Server) sendLater(build func(ctx context.Context) (mail.Message, bool)) {
	// The lock orders every bg.Add before CloseMail, so WaitBackground never
	// races with a new job and nothing is sent on a closed queue.
	s.mailMu.Lock()
	defer s.mailMu.Unlock()
	if s.mailClosed {
		s.Log.Warn("email dropped: server is shutting down")
		return
	}
	s.mailOnce.Do(func() {
		s.mailJobs = make(chan mailJob, mailQueue)
		for i := 0; i < mailSenders; i++ {
			go s.mailSender()
		}
	})
	s.bg.Add(1)
	select {
	case s.mailJobs <- build:
	default:
		s.bg.Done()
		s.Log.Warn("email dropped: mail queue is full")
	}
}

// CloseMail stops taking new emails at shutdown; the queued ones still go
// out (wait with WaitBackground) and the senders then stop. Safe to repeat.
func (s *Server) CloseMail() {
	s.mailMu.Lock()
	defer s.mailMu.Unlock()
	if s.mailClosed {
		return
	}
	s.mailClosed = true
	if s.mailJobs != nil {
		close(s.mailJobs)
	}
}

func (s *Server) mailSender() {
	for build := range s.mailJobs {
		func() {
			defer s.bg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
			defer cancel()
			if m, ok := build(ctx); ok {
				_ = s.send(ctx, m)
			}
		}()
	}
}

// WaitBackground waits (up to the timeout) for queued emails at shutdown.
func (s *Server) WaitBackground(timeout time.Duration) {
	done := make(chan struct{})
	go func() { s.bg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

// mailErrKind names an SMTP failure without its text: server replies can
// quote the recipient's address, which must not reach the log.
func mailErrKind(err error) string {
	var ne net.Error
	var te *textproto.Error
	switch {
	case errors.As(err, &ne):
		return "network"
	case errors.As(err, &te):
		return "smtp " + strconv.Itoa(te.Code)
	}
	return "other"
}

// send delivers an email; the address and text never reach the log.
func (s *Server) send(ctx context.Context, m mail.Message) error {
	if strings.HasSuffix(m.To, ".invalid") { // placeholder of a Yandex account without an address
		return errors.New("no address")
	}
	if s.Mailer == nil {
		s.Log.Warn("email not sent: SMTP is not configured")
		return errors.New("mail not configured")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := s.Mailer.Send(ctx, m); err != nil {
		s.Log.Error("email not sent", "reason", mailErrKind(err))
		return err
	}
	return nil
}

func (s *Server) link(path, token string) string {
	return strings.TrimRight(s.Cfg.AppURL, "/") + path + "?token=" + token
}

// verificationMail issues a confirmation link and builds its email.
func (s *Server) verificationMail(ctx context.Context, u store.User) (mail.Message, error) {
	tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenVerify, verifyTTL)
	if err != nil {
		return mail.Message{}, err
	}
	return mail.Message{To: u.Email, Subject: "Подтвердите почту на договор.ai", Text: "Здравствуйте!\n\n" +
		"Чтобы подтвердить адрес и скачивать документы, войдите в аккаунт и откройте ссылку:\n" + s.link("/verify", tok) + "\n\n" +
		"Ссылка действует 24 часа. Если вы не регистрировались на договор.ai, просто удалите это письмо.\n"}, nil
}

// sendVerification issues a confirmation link and emails it now.
func (s *Server) sendVerification(ctx context.Context, u store.User) error {
	m, err := s.verificationMail(ctx, u)
	if err != nil {
		return err
	}
	return s.send(ctx, m)
}

// reportYandexLink records a new link of Yandex ID to an existing account
// and tells the owner by email: a silent change of sign-in methods would hide
// a takeover.
func (s *Server) reportYandexLink(ctx context.Context, u store.User, event string) {
	var text string
	switch event {
	case store.YandexLinked:
		text = "К вашему аккаунту на договор.ai привязан вход через Яндекс ID. Если это были не вы, смените пароль и напишите в поддержку.\n"
	case store.YandexTakeover:
		text = "Вы вошли через Яндекс ID. На этот адрес был зарегистрирован аккаунт без подтверждения почты; теперь он ваш. " +
			"Пароль, заданный при той регистрации, больше не действует, все её сеансы завершены. " +
			"Если документы и карточки в аккаунте создавали не вы, удалите их в кабинете. Задать пароль можно через «Забыли пароль?».\n"
	default:
		return
	}
	if err := s.Store.AddAudit(ctx, u.ID, "user.yandex_"+event, u.ID.String(), nil); err != nil {
		s.Log.Error("audit yandex link", "err", err)
	}
	to := u.Email
	s.sendLater(func(context.Context) (mail.Message, bool) {
		return mail.Message{To: to, Subject: "Вход через Яндекс ID на договор.ai", Text: "Здравствуйте!\n\n" + text}, true
	})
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
	if !s.limit(w, r, "token-ip:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 30, 15*time.Minute) {
		return
	}
	u, err := s.Store.VerifyEmail(r.Context(), req.Token, sessionFrom(r).User.ID)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_token", "Ссылка устарела, уже использована или пришла для другого аккаунта. Войдите в аккаунт, на который пришло письмо")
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
	if !validEmail(req.Email) {
		// Says nothing about accounts: only that the address is malformed.
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте поля формы", "fields": map[string]string{"email": "Введите корректный адрес почты"}})
		return
	}
	ip := httpx.ClientIP(r, s.Cfg.ProxyHops)
	if !s.limit(w, r, "forgot-ip:"+ip, 10, time.Hour) || !s.limit(w, r, "forgot-email:"+emailKey(req.Email), 3, time.Hour) {
		return
	}
	email := req.Email
	s.sendLater(func(ctx context.Context) (mail.Message, bool) {
		u, err := s.Store.UserByEmail(ctx, email)
		if err != nil || u.BlockedAt != nil || !s.selfResetAllowed(ctx, u) {
			return mail.Message{}, false
		}
		tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenReset, resetTTL)
		if err != nil {
			s.Log.Error("reset token", "err", err)
			return mail.Message{}, false
		}
		return mail.Message{To: u.Email, Subject: "Сброс пароля на договор.ai", Text: "Здравствуйте!\n\n" +
			"Чтобы задать новый пароль, откройте ссылку:\n" + s.link("/reset", tok) + "\n\n" +
			"Ссылка действует 1 час. Если вы не просили сбросить пароль, ничего не делайте: старый пароль продолжит работать.\n"}, true
	})
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var req tokenReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	if !s.limit(w, r, "token-ip:"+httpx.ClientIP(r, s.Cfg.ProxyHops), 30, 15*time.Minute) {
		return
	}
	if err := auth.CheckPasswordPolicy(req.Password); err != nil {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте поля формы", "fields": map[string]string{"password": capitalize(err.Error())}})
		return
	}
	if u, err := s.Store.TokenUser(r.Context(), req.Token, store.TokenReset); err == nil && !s.selfResetAllowed(r.Context(), u) {
		httpx.Error(w, http.StatusForbidden, "staff_reset", "Пароль сотрудника без двухфакторного входа меняет администратор: обратитесь к нему")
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
	} else if time.Since(sessionFrom(r).CreatedAt) > reauthWindow {
		// No password to ask: a fresh Yandex sign-in proves the owner.
		httpx.Error(w, http.StatusForbidden, "reauth", "Войдите через Яндекс ещё раз и сразу удалите аккаунт: так мы убедимся, что это вы")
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

// templateRefresh is how often each instance re-reads templates, so changes
// made through another instance show within this time.
const templateRefresh = 30 * time.Second

// RunTemplateRefresh keeps this instance's template cache in step with the
// database until ctx ends.
func (s *Server) RunTemplateRefresh(ctx context.Context) {
	s.Templates.run(ctx, templateRefresh, func(err error) { s.Log.Error("templates refresh", "err", err) })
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
