package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/auth"
	"github.com/dogovor-ai/api/internal/errtrack"
	"github.com/dogovor-ai/api/internal/httpx"
	"github.com/dogovor-ai/api/internal/store"
)

type credentials struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	Name     string `json:"name"`
}

type registration struct {
	credentials
	// Consent: the terms and the processing of personal data are accepted.
	Consent      bool   `json:"consent"`
	CaptchaToken string `json:"captchaToken"`
}

type publicUser struct {
	ID            string `json:"id"`
	Email         string `json:"email"`
	Name          string `json:"name"`
	Role          string `json:"role"`
	EmailVerified bool   `json:"emailVerified"`
	// HasPassword tells the account page how to confirm deletion.
	HasPassword bool `json:"hasPassword"`
}

func toPublic(u store.User) publicUser {
	return publicUser{u.ID.String(), u.Email, u.Name, string(u.Role), u.EmailVerifiedAt != nil, u.PasswordHash != nil}
}

const blockedMsg = "Аккаунт заблокирован. Напишите в поддержку"

// limit applies a fixed-window rate limit; it writes 429 and returns false
// when exceeded. Fails open on DB errors (logged) to keep login available.
func (s *Server) limit(w http.ResponseWriter, r *http.Request, key string, n int, window time.Duration) bool {
	ok, err := s.limiter().Hit(r.Context(), key, n, window)
	if err != nil {
		s.Log.Error("rate limit", "err", err)
		return true
	}
	if !ok {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток. Попробуйте позже")
	}
	return ok
}

func (s *Server) register(w http.ResponseWriter, r *http.Request) {
	var reg registration
	if err := httpx.Decode(w, r, &reg); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	c := reg.credentials
	ip := httpx.ClientIP(r, s.Cfg.ProxyHops)
	// Captcha first: failed attempts do not spend the address's sign-ups
	// (review 08.12); API_PER_MINUTE_IP bounds the checks sent to Yandex.
	if !s.checkCaptcha(w, r, reg.CaptchaToken) || !s.limit(w, r, "register:"+ip, max(s.Cfg.RegisterPerHour, 1), time.Hour) {
		return
	}
	fieldErrs := map[string]string{}
	if !validEmail(c.Email) {
		fieldErrs["email"] = "Введите корректный адрес почты латиницей"
	}
	if err := auth.CheckPasswordPolicy(c.Password); err != nil {
		fieldErrs["password"] = capitalize(err.Error())
	}
	if len([]rune(c.Name)) > 100 {
		fieldErrs["name"] = "Слишком длинное имя"
	}
	if !reg.Consent {
		fieldErrs["consent"] = "Нужно согласие с условиями и обработкой персональных данных"
	}
	if len(fieldErrs) > 0 {
		httpx.JSON(w, http.StatusUnprocessableEntity, map[string]any{"error": "validation", "message": "Проверьте поля формы", "fields": fieldErrs})
		return
	}
	// Same limit for a new and a taken address: it bounds the emails one
	// address can receive and says nothing about whether it is registered.
	if !s.limit(w, r, "register-email:"+emailKey(c.Email), 3, time.Hour) {
		return
	}
	hash, err := auth.HashPassword(c.Password)
	if err != nil {
		s.fail(w, err)
		return
	}
	// The answer is the same for a new and a taken address and starts no
	// session, so sign-up cannot tell whether someone is our client (audit
	// 09.12). The owner of a taken address gets «you already have an account»
	// (or a fresh confirmation link if it was never confirmed); a new person
	// signs in through the link in the confirmation email, or with the
	// password. The email goes in the background: a slow SMTP must not stall
	// sign-up, nor make the two answers differ in time.
	u, err := s.Store.CreateUser(r.Context(), c.Email, c.Name, hash)
	switch {
	case errors.Is(err, store.ErrEmailTaken):
		old, lerr := s.Store.UserByEmail(r.Context(), c.Email)
		if lerr != nil {
			s.fail(w, lerr)
			return
		}
		kind := store.MailAccountExists
		if old.EmailVerifiedAt == nil && old.PasswordHash != nil {
			kind = store.MailVerify
		}
		s.enqueueMail(r.Context(), kind, &old.ID)
	case err != nil:
		s.fail(w, err)
		return
	default:
		s.enqueueMail(r.Context(), store.MailVerify, &u.ID)
	}
	httpx.JSON(w, http.StatusAccepted, map[string]string{"status": "check_email"})
}

type loginReq struct {
	credentials
	CaptchaToken string `json:"captchaToken"`
}

// Failed sign-ins per address in loginFailWin (audit 09.12). Only failures
// count, so signing in often locks nobody out. After loginFailCaptcha the
// address needs the captcha rather than a block, so a stranger guessing
// cannot lock the owner out; without captcha keys loginFailMax blocks.
const (
	loginFailWin     = 15 * time.Minute
	loginFailCaptcha = 5
	loginFailMax     = 10
)

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	var req loginReq
	if err := httpx.Decode(w, r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "bad_request", "Некорректный запрос")
		return
	}
	c := req.credentials
	ip := httpx.ClientIP(r, s.Cfg.ProxyHops)
	if !s.limit(w, r, "login-ip:"+ip, max(s.Cfg.LoginPerIP, 1), 15*time.Minute) {
		return
	}
	failKey := "login-fail:" + emailKey(c.Email)
	fails, err := s.limiter().Count(r.Context(), failKey, loginFailWin)
	if err != nil {
		// Like the other sign-in limits: a broken counter does not lock
		// everyone out; the per-address IP limit above still applies.
		s.Log.Error("rate limit", "err", err)
	}
	switch {
	case fails >= loginFailCaptcha && s.captchaOn():
		if strings.TrimSpace(req.CaptchaToken) == "" {
			httpx.Error(w, http.StatusBadRequest, "captcha_required", "Слишком много неудачных попыток. Подтвердите, что вы не робот")
			return
		}
		if !s.checkCaptcha(w, r, req.CaptchaToken) {
			return
		}
	case fails >= loginFailMax:
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "Слишком много попыток. Попробуйте позже")
		return
	}
	failed := func() {
		if _, err := s.limiter().Hit(r.Context(), failKey, loginFailMax, loginFailWin); err != nil {
			s.Log.Error("rate limit", "err", err)
		} else if fails+1 == loginFailCaptcha {
			go s.securityNotice("5 неудачных входов в один аккаунт за 15 минут (дальше — с капчей)", uuid.Nil)
		}
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", "Неверная почта или пароль")
	}
	u, err := s.Store.UserByEmail(r.Context(), c.Email)
	if err != nil || u.PasswordHash == nil {
		auth.DummyVerify(c.Password)
		failed()
		return
	}
	if !auth.VerifyPassword(*u.PasswordHash, c.Password) {
		failed()
		return
	}
	if u.BlockedAt != nil {
		httpx.Error(w, http.StatusForbidden, "blocked", blockedMsg)
		return
	}
	s.startSession(w, r, u)
}

func (s *Server) startSession(w http.ResponseWriter, r *http.Request, u store.User) {
	// A fresh token on every login (session fixation protection).
	if c, err := r.Cookie(s.cookieName(sessionCookie)); err == nil {
		_ = s.Store.DeleteSession(r.Context(), c.Value)
	}
	tok, csrf, err := s.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.setSessionCookies(w, tok, csrf)
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toPublic(u)})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(s.cookieName(sessionCookie)); err == nil {
		_ = s.Store.DeleteSession(r.Context(), c.Value)
	}
	s.clearSessionCookies(w)
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	sess := sessionFrom(r)
	if sess == nil {
		httpx.JSON(w, http.StatusOK, map[string]any{"user": nil})
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"user": toPublic(sess.User)})
}

func (s *Server) fail(w http.ResponseWriter, err error) {
	// A deploy stopping the server cuts the request: say so.
	// The browser left (closed the page, navigated away): not a server
	// error, and nobody reads the answer. 499 as in nginx.
	if errors.Is(err, context.Canceled) && s.stopping.Load() {
		s.Log.Warn("request cut: server stopping")
		httpx.Error(w, http.StatusServiceUnavailable, "unavailable", "Сервер перезапускается. Попробуйте ещё раз через минуту")
		return
	}
	if errors.Is(err, context.Canceled) {
		s.Log.Debug("request canceled by the client")
		w.WriteHeader(499)
		return
	}
	s.Log.Error("internal", "err", err)
	errtrack.Report(w, err)
	httpx.Error(w, http.StatusInternalServerError, "internal", "Внутренняя ошибка. Попробуйте ещё раз")
}

// ---------- Yandex ID (OAuth 2.0 authorization code) ----------

// YandexEndpoints are overridable in tests.
type YandexEndpoints struct{ Authorize, Token, Info string }

var defaultYandex = YandexEndpoints{
	Authorize: "https://oauth.yandex.ru/authorize",
	Token:     "https://oauth.yandex.ru/token",
	Info:      "https://login.yandex.ru/info?format=json",
}

func (s *Server) yandexRedirectURI() string {
	return strings.TrimRight(s.Cfg.AppURL, "/") + "/api/auth/yandex/callback"
}

func (s *Server) yandexStart(w http.ResponseWriter, r *http.Request) {
	if s.Cfg.YandexClientID == "" {
		http.Redirect(w, r, s.Cfg.AppURL+"/login?error=yandex_not_configured", http.StatusFound)
		return
	}
	state := auth.NewToken()
	http.SetCookie(w, &http.Cookie{Name: s.cookieName("oauth_state"), Value: state, Path: "/", MaxAge: 600, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	if next := safeNext(r.URL.Query().Get("next")); next != "" {
		http.SetCookie(w, &http.Cookie{Name: s.cookieName("oauth_next"), Value: next, Path: "/", MaxAge: 600, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	}
	q := url.Values{"response_type": {"code"}, "client_id": {s.Cfg.YandexClientID}, "redirect_uri": {s.yandexRedirectURI()}, "state": {state}}
	http.Redirect(w, r, s.Yandex.Authorize+"?"+q.Encode(), http.StatusFound)
}

func (s *Server) yandexCallback(w http.ResponseWriter, r *http.Request) {
	fail := func() { http.Redirect(w, r, s.Cfg.AppURL+"/login?error=yandex_failed", http.StatusFound) }
	c, err := r.Cookie(s.cookieName("oauth_state"))
	if err != nil || c.Value == "" || r.URL.Query().Get("state") != c.Value {
		fail()
		return
	}
	http.SetCookie(w, &http.Cookie{Name: s.cookieName("oauth_state"), Value: "", Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.Cfg.CookieSecure, SameSite: http.SameSiteLaxMode})
	code := r.URL.Query().Get("code")
	if code == "" {
		fail()
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "client_id": {s.Cfg.YandexClientID}, "client_secret": {s.Cfg.YandexClientSecret}}
	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, s.Yandex.Token, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	if err := doJSON(req, &tok); err != nil || tok.AccessToken == "" {
		s.Log.Warn("yandex token exchange failed")
		fail()
		return
	}
	req, _ = http.NewRequestWithContext(ctx, http.MethodGet, s.Yandex.Info, nil)
	req.Header.Set("Authorization", "OAuth "+tok.AccessToken)
	var info struct {
		ID           string `json:"id"`
		DefaultEmail string `json:"default_email"`
		RealName     string `json:"real_name"`
		DisplayName  string `json:"display_name"`
	}
	if err := doJSON(req, &info); err != nil || info.ID == "" {
		fail()
		return
	}
	name := info.RealName
	if name == "" {
		name = info.DisplayName
	}
	u, event, err := s.Store.UpsertYandexUser(r.Context(), info.ID, info.DefaultEmail, name)
	if err != nil {
		s.Log.Error("yandex upsert", "err", err)
		fail()
		return
	}
	s.reportYandexLink(r.Context(), u, event)
	if u.BlockedAt != nil {
		http.Redirect(w, r, s.Cfg.AppURL+"/login?error=blocked", http.StatusFound)
		return
	}
	token, csrf, err := s.Store.CreateSession(r.Context(), u.ID)
	if err != nil {
		fail()
		return
	}
	s.setSessionCookies(w, token, csrf)
	next := "/account"
	if c, err := r.Cookie(s.cookieName("oauth_next")); err == nil && safeNext(c.Value) != "" {
		next = c.Value
	}
	http.Redirect(w, r, s.Cfg.AppURL+next, http.StatusFound)
}

// safeNext only allows local paths (open-redirect protection).
func safeNext(p string) string {
	if strings.HasPrefix(p, "/") && !strings.HasPrefix(p, "//") && !strings.Contains(p, "\\") && len(p) < 500 {
		return p
	}
	return ""
}

var httpClient = &http.Client{Timeout: 15 * time.Second}

func doJSON(req *http.Request, out any) error {
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return errors.New(res.Status)
	}
	return json.NewDecoder(http.MaxBytesReader(nil, res.Body, 1<<20)).Decode(out)
}

func capitalize(s string) string {
	r := []rune(s)
	if len(r) == 0 {
		return s
	}
	return strings.ToUpper(string(r[0])) + string(r[1:])
}
