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
	"github.com/google/uuid"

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

// mailErrKind names an SMTP failure without its text: server replies can
// quote the recipient's address, which must not reach the log.
func mailErrKind(err error) string {
	var ne net.Error
	var te *textproto.Error
	switch {
	case errors.Is(err, errMailPanic):
		return "panic"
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
		return errNoAddress
	}
	if s.Mailer == nil {
		s.Log.Warn("email not sent: SMTP is not configured")
		return errMailNotConfigured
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
		"Чтобы подтвердить адрес и войти в аккаунт, откройте ссылку:\n" + s.link("/verify", tok) + "\n\n" +
		"Ссылка действует 24 часа. Если вы не регистрировались на договор.ai, просто удалите это письмо.\n"}, nil
}

// accountExistsMail answers a sign-up with a taken address, to its owner.
func (s *Server) accountExistsMail(u store.User) mail.Message {
	base := strings.TrimRight(s.Cfg.AppURL, "/")
	return mail.Message{To: u.Email, Subject: "Вы уже зарегистрированы на договор.ai", Text: "Здравствуйте!\n\n" +
		"Кто-то (возможно, вы) пытался зарегистрироваться на договор.ai с этим адресом. Аккаунт с ним уже есть, новый не создан.\n\n" +
		"Войти: " + base + "/login\n" +
		"Забыли пароль: " + base + "/forgot\n\n" +
		"Если это были не вы, ничего делать не нужно: без доступа к этой почте в аккаунт не войти.\n"}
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
	kind := map[string]string{store.YandexLinked: store.MailYandexLinked, store.YandexTakeover: store.MailYandexTakeover}[event]
	if kind == "" {
		return
	}
	if err := s.Store.AddAudit(ctx, u.ID, "user.yandex_"+event, u.ID.String(), nil); err != nil {
		s.Log.Error("audit yandex link", "err", err)
	}
	s.enqueueMail(ctx, kind, &u.ID)
}

// yandexMail tells the owner about a new sign-in method.
func yandexMail(kind string, u store.User) mail.Message {
	text := "К вашему аккаунту на договор.ai привязан вход через Яндекс ID. Если это были не вы, смените пароль и напишите в поддержку.\n"
	if kind == store.MailYandexTakeover {
		text = "Вы вошли через Яндекс ID. На этот адрес был зарегистрирован аккаунт без подтверждения почты; теперь он ваш. " +
			"Пароль, заданный при той регистрации, больше не действует, все её сеансы завершены. " +
			"Если документы и карточки в аккаунте создавали не вы, удалите их в кабинете. Задать пароль можно через «Забыли пароль?».\n"
	}
	return mail.Message{To: u.Email, Subject: "Вход через Яндекс ID на договор.ai", Text: "Здравствуйте!\n\n" + text}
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
	// The link proves the address, so it also signs in (sign-up starts no
	// session since 09.12). The token is single-use, hashed and lives 24 h,
	// like a reset link; staff still need 2FA for the admin pages.
	u, err := s.Store.VerifyEmail(r.Context(), req.Token, uuid.Nil)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusBadRequest, "bad_token", "Ссылка устарела или уже использована. Войдите с паролем или запросите письмо ещё раз")
		return
	} else if err != nil {
		s.fail(w, err)
		return
	}
	if u.BlockedAt != nil {
		httpx.Error(w, http.StatusForbidden, "blocked", blockedMsg)
		return
	}
	if sess := sessionFrom(r); sess != nil && sess.User.ID == u.ID {
		httpx.JSON(w, http.StatusOK, map[string]any{"user": toPublic(u)})
		return
	}
	s.startSession(w, r, u)
}

type forgotReq struct {
	Email        string `json:"email"`
	CaptchaToken string `json:"captchaToken"`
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
	// The per-address limit comes after the captcha: a bot without one must
	// not use up someone's resets (review 08.12).
	if !s.limit(w, r, "forgot-ip:"+ip, 10, time.Hour) || !s.checkCaptcha(w, r, req.CaptchaToken) ||
		!s.limit(w, r, "forgot-email:"+emailKey(req.Email), 3, time.Hour) {
		return
	}
	// The lookup and the insert run for every address, so the timing does not
	// tell whether it is registered; an unknown one queues an empty job.
	var id *uuid.UUID
	u, err := s.Store.UserByEmail(r.Context(), req.Email)
	switch {
	case err == nil:
		id = &u.ID
	case !errors.Is(err, store.ErrNotFound) && !errors.Is(err, context.Canceled):
		// The answer stays the same; the log has no address.
		s.Log.Error("forgot password: user lookup", "err", err)
	}
	s.enqueueMail(r.Context(), store.MailReset, id)
	w.WriteHeader(http.StatusNoContent)
}

// resetMail issues a reset link and builds its email.
func (s *Server) resetMail(ctx context.Context, u store.User) (mail.Message, error) {
	tok, err := s.Store.IssueEmailToken(ctx, u.ID, store.TokenReset, resetTTL)
	if err != nil {
		return mail.Message{}, err
	}
	return mail.Message{To: u.Email, Subject: "Сброс пароля на договор.ai", Text: "Здравствуйте!\n\n" +
		"Чтобы задать новый пароль, откройте ссылку:\n" + s.link("/reset", tok) + "\n\n" +
		"Ссылка действует 1 час. Если вы не просили сбросить пароль, ничего не делайте: старый пароль продолжит работать.\n"}, nil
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
		s.runRetention(ctx)
		if r, err := s.Store.Cleanup(ctx); err != nil {
			s.Log.Error("cleanup", "err", err)
		} else if r.Sessions+r.Tokens+r.Counters > 0 {
			s.Log.Info("cleanup", "sessions", r.Sessions, "tokens", r.Tokens, "counters", r.Counters, "drafts", r.Drafts, "feedback", r.Feedback)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Hour):
		}
	}
}
