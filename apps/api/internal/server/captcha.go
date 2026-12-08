package server

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/dogovor-ai/api/internal/httpx"
)

// defaultCaptchaURL is Yandex SmartCaptcha's server check.
const defaultCaptchaURL = "https://smartcaptcha.yandexcloud.net/validate"

var captchaClient = &http.Client{Timeout: 5 * time.Second}

// captchaOn: both keys are set (owner, 08.12: the captcha is switched on by
// the keys, like Telegram and Yandex ID).
func (s *Server) captchaOn() bool {
	return s.Cfg.CaptchaClientKey != "" && s.Cfg.CaptchaServerKey != ""
}

// captchaConfig gives the widget its public key; empty when the captcha is off.
func (s *Server) captchaConfig(w http.ResponseWriter, _ *http.Request) {
	key := ""
	if s.captchaOn() {
		key = s.Cfg.CaptchaClientKey
	}
	w.Header().Set("Cache-Control", "public, max-age=300")
	httpx.JSON(w, http.StatusOK, map[string]string{"siteKey": key})
}

// checkCaptcha passes the visitor when the captcha is off or the token is
// accepted; otherwise it writes 400 and returns false. When Yandex itself
// cannot answer, the visitor passes (as Yandex advises): the rate limits stay
// in force, and an outage of the check must not close sign-up.
func (s *Server) checkCaptcha(w http.ResponseWriter, r *http.Request, token string) bool {
	if !s.captchaOn() {
		return true
	}
	token = strings.TrimSpace(token)
	if token != "" && len(token) <= 4096 {
		ok, err := s.validateCaptcha(r.Context(), token, httpx.ClientIP(r, s.Cfg.ProxyHops))
		if err != nil {
			s.Log.Warn("captcha check unavailable; letting through", "err", err)
			return true
		}
		if ok {
			return true
		}
	}
	httpx.Error(w, http.StatusBadRequest, "captcha_failed", "Подтвердите, что вы не робот")
	return false
}

// validateCaptcha asks Yandex about the token. An error means no answer.
func (s *Server) validateCaptcha(ctx context.Context, token, ip string) (bool, error) {
	endpoint := s.CaptchaURL
	if endpoint == "" {
		endpoint = defaultCaptchaURL
	}
	form := url.Values{"secret": {s.Cfg.CaptchaServerKey}, "token": {token}, "ip": {ip}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return false, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := captchaClient.Do(req)
	if err != nil {
		return false, err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return false, &captchaStatusError{res.StatusCode}
	}
	var out struct {
		Status string `json:"status"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&out); err != nil {
		return false, err
	}
	return out.Status == "ok", nil
}

type captchaStatusError struct{ code int }

func (e *captchaStatusError) Error() string {
	return "captcha validate: HTTP " + http.StatusText(e.code)
}
