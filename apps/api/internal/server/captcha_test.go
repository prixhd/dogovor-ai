package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/dogovor-ai/api/internal/auth"
)

// fakeCaptcha stands in for Yandex SmartCaptcha's /validate: the token "good"
// passes, "down" makes the service fail, anything else is rejected.
type fakeCaptcha struct {
	mu    sync.Mutex
	calls []string // "token|ip"
}

func (f *fakeCaptcha) server(t *testing.T) *httptest.Server {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Method != http.MethodPost || r.PostForm.Get("secret") != "srv-key" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		f.mu.Lock()
		f.calls = append(f.calls, r.PostForm.Get("token")+"|"+r.PostForm.Get("ip"))
		f.mu.Unlock()
		switch r.PostForm.Get("token") {
		case "good":
			_, _ = w.Write([]byte(`{"status":"ok","message":"","host":"app.test"}`))
		case "down":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			_, _ = w.Write([]byte(`{"status":"failed","message":"Token invalid or expired."}`))
		}
	}))
	t.Cleanup(ts.Close)
	return ts
}

func captchaServer(t *testing.T) (*httptest.Server, *Server, *fakeCaptcha) {
	f := &fakeCaptcha{}
	fs := f.server(t)
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.CaptchaClientKey, s.Cfg.CaptchaServerKey = "site-key", "srv-key"
		s.CaptchaURL = fs.URL
	})
	return ts, s, f
}

func TestCaptchaConfig(t *testing.T) {
	off, _ := newTestServer(t)
	if r := newClient(t, off).do("GET", "/captcha/config", nil); r.Code != 200 || !strings.Contains(r.Body, `"siteKey":""`) {
		t.Fatalf("off: %d %s", r.Code, r.Body)
	}
	on, _, _ := captchaServer(t)
	if r := newClient(t, on).do("GET", "/captcha/config", nil); r.Code != 200 || !strings.Contains(r.Body, `"siteKey":"site-key"`) {
		t.Fatalf("on: %d %s", r.Code, r.Body)
	}
}

func TestCaptchaGuardsRegistration(t *testing.T) {
	ts, _, f := captchaServer(t)
	body := func(token string) map[string]any {
		return map[string]any{"email": uniqueEmail(), "password": testPassword, "name": "Тест", "consent": true, "captchaToken": token}
	}
	c := newClient(t, ts)
	for _, token := range []string{"", "bad"} {
		if r := c.do("POST", "/auth/register", body(token)); r.Code != 400 || !strings.Contains(r.Body, "captcha_failed") {
			t.Fatalf("token %q: %d %s", token, r.Code, r.Body)
		}
	}
	if r := c.do("POST", "/auth/register", body("good")); r.Code != 202 {
		t.Fatalf("good token: %d %s", r.Code, r.Body)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	// The empty token never reaches Yandex; the visitor's address is sent.
	if len(f.calls) != 2 || f.calls[1] != "good|"+c.ip {
		t.Fatalf("calls: %v", f.calls)
	}
}

// Yandex's advice: when the check itself fails (not 200), let the visitor in;
// the other limits still stand.
func TestCaptchaServiceDownLetsThrough(t *testing.T) {
	ts, _, _ := captchaServer(t)
	r := newClient(t, ts).do("POST", "/auth/password/forgot", map[string]any{"email": uniqueEmail(), "captchaToken": "down"})
	if r.Code >= 400 {
		t.Fatalf("service down: %d %s", r.Code, r.Body)
	}
}

func TestCaptchaGuardsForgotAndGuestSupport(t *testing.T) {
	ts, _, _ := captchaServer(t)
	c := newClient(t, ts)
	if r := c.do("POST", "/auth/password/forgot", map[string]any{"email": uniqueEmail(), "captchaToken": "bad"}); r.Code != 400 || !strings.Contains(r.Body, "captcha_failed") {
		t.Fatalf("forgot: %d %s", r.Code, r.Body)
	}
	sts0, s, _ := supportServer(t)
	u := newClient(t, sts0)
	u.register() // before the captcha is switched on
	s.Cfg.CaptchaClientKey, s.Cfg.CaptchaServerKey = "site-key", "srv-key"
	f := &fakeCaptcha{}
	s.CaptchaURL = f.server(t).URL
	sts := httptest.NewServer(s.Router())
	t.Cleanup(sts.Close)
	g := newClient(t, sts)
	b := guestBody(uniq("cap"))
	if r := g.do("POST", "/support/requests", b); r.Code != 400 || !strings.Contains(r.Body, "captcha_failed") {
		t.Fatalf("guest support without token: %d %s", r.Code, r.Body)
	}
	b["captchaToken"] = "good"
	if r := g.do("POST", "/support/requests", b); r.Code != 201 {
		t.Fatalf("guest support: %d %s", r.Code, r.Body)
	}
	// A signed-in user is not asked.
	if r := u.do("POST", "/support/requests", map[string]any{"topic": "support", "category": "login", "message": "не могу войти уже час"}); r.Code != 201 {
		t.Fatalf("user support: %d %s", r.Code, r.Body)
	}
}

// Review 08.12: failed captcha attempts must not use up a victim's password
// resets (3 an hour per address) or the sign-up limit of an address.
func TestCaptchaFailuresDoNotSpendLimits(t *testing.T) {
	ts, s, _ := captchaServer(t)
	s.Cfg.RegisterPerHour = 2
	victim := uniqueEmail()
	for i := 0; i < 5; i++ {
		newClient(t, ts).do("POST", "/auth/password/forgot", map[string]any{"email": victim, "captchaToken": "bad"})
	}
	if r := newClient(t, ts).do("POST", "/auth/password/forgot", map[string]any{"email": victim, "captchaToken": "good"}); r.Code >= 400 {
		t.Fatalf("real reset after bot attempts: %d %s", r.Code, r.Body)
	}
	c := newClient(t, ts)
	for i := 0; i < 3; i++ {
		c.do("POST", "/auth/register", map[string]any{"email": uniqueEmail(), "password": testPassword, "name": "Тест", "consent": true, "captchaToken": "bad"})
	}
	if r := c.do("POST", "/auth/register", map[string]any{"email": uniqueEmail(), "password": testPassword, "name": "Тест", "consent": true, "captchaToken": "good"}); r.Code != 202 {
		t.Fatalf("sign-up after failed captchas: %d %s", r.Code, r.Body)
	}
}

// Audit 09.12: with captcha keys, failures on an address ask for the
// captcha instead of blocking, so a stranger cannot lock the owner out.
func TestLoginAsksCaptchaAfterFailures(t *testing.T) {
	ts, s, _ := captchaServer(t)
	email := uniqueEmail()
	hash, err := auth.HashPassword(testPassword)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.CreateUser(context.Background(), email, "", hash); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < loginFailCaptcha; i++ {
		newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": email, "password": "wrong-password"})
	}
	owner := newClient(t, ts)
	if r := owner.do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword}); r.Code != 400 || !strings.Contains(r.Body, "captcha_required") {
		t.Fatalf("without captcha: %d %s", r.Code, r.Body)
	}
	if r := owner.do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword, "captchaToken": "bad"}); r.Code != 400 {
		t.Fatalf("bad captcha: %d %s", r.Code, r.Body)
	}
	for i := 0; i < loginFailMax; i++ {
		newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": email, "password": "wrong-password", "captchaToken": "good"})
	}
	if r := owner.do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword, "captchaToken": "good"}); r.Code != 200 {
		t.Fatalf("owner with captcha after many failures: %d %s", r.Code, r.Body)
	}
}
