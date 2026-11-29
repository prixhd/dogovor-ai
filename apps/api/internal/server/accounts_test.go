package server

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
)

func TestRegisterNeedsConsentAndSendsConfirmation(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	email := uniqueEmail()
	r := c.do("POST", "/auth/register", map[string]any{"email": email, "password": testPassword})
	if r.Code != 422 || !strings.Contains(r.Body, `"consent"`) {
		t.Fatalf("without consent: %d %s", r.Code, r.Body)
	}
	email = c.registerUnverified()
	var me struct {
		User struct{ EmailVerified, HasPassword bool }
	}
	c.do("GET", "/auth/me", nil).JSON(t, &me)
	if me.User.EmailVerified || !me.User.HasPassword {
		t.Fatalf("new account: %+v", me.User)
	}
	m := c.mailTo(email)
	if !strings.Contains(m.Text, "http://app.test/verify?token=") || !strings.Contains(m.Subject, "Подтвердите") {
		t.Fatalf("email: %+v", m)
	}
}

func TestDownloadWaitsForConfirmation(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	email := c.registerUnverified()
	var created struct{ Document struct{ ID string } }
	r := c.do("POST", "/documents", map[string]any{"templateSlug": "zaym", "title": "Заём", "data": map[string]any{}})
	if r.Code != 201 && r.Code != 200 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	r.JSON(t, &created)
	if r := c.do("GET", "/documents/"+created.Document.ID+"/export?format=docx", nil); r.Code != 403 || !strings.Contains(r.Body, "email_unverified") {
		t.Fatalf("unconfirmed download: %d %s", r.Code, r.Body)
	}
	c.confirmEmail(email)
	// Past the confirmation gate (the empty questionnaire is reported next).
	if r := c.do("GET", "/documents/"+created.Document.ID+"/export?format=docx", nil); r.Code == 403 {
		t.Fatalf("confirmed download still refused: %s", r.Body)
	}
	if r := c.do("POST", "/auth/verify", map[string]string{"token": tokenIn(t, c.mailTo(email))}); r.Code != 400 {
		t.Fatalf("link used twice: %d", r.Code)
	}
}

func TestResendConfirmation(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	email := c.registerUnverified()
	first := tokenIn(t, c.mailTo(email))
	if r := c.do("POST", "/auth/verify/resend", nil); r.Code != 204 {
		t.Fatalf("resend: %d %s", r.Code, r.Body)
	}
	if tokenIn(t, c.mailTo(email)) == first {
		t.Fatal("same link resent")
	}
	if r := c.do("POST", "/auth/verify", map[string]string{"token": first}); r.Code != 400 {
		t.Fatal("the earlier link still works")
	}
	for i := 0; i < 2; i++ {
		c.do("POST", "/auth/verify/resend", nil)
	}
	if r := c.do("POST", "/auth/verify/resend", nil); r.Code != 429 {
		t.Fatalf("resend limit: %d", r.Code)
	}
	c.confirmEmail(email)
	if r := c.do("POST", "/auth/verify/resend", nil); r.Code != 409 && r.Code != 429 {
		t.Fatalf("resend after confirmation: %d", r.Code)
	}
}

// waitMail polls for the background password-reset email.
func waitMail(t *testing.T, c *client, to, subject string) string {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if v, ok := mailers.Load(c.base); ok {
			if m, ok := v.(*mail.Memory).Last(to); ok && strings.Contains(m.Subject, subject) {
				return tokenIn(t, m)
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no %q email to %s", subject, to)
	return ""
}

func TestPasswordReset(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	email := c.register()
	other := newClient(t, ts)
	if r := other.do("POST", "/auth/password/forgot", map[string]string{"email": email}); r.Code != 204 {
		t.Fatalf("forgot: %d %s", r.Code, r.Body)
	}
	if r := other.do("POST", "/auth/password/forgot", map[string]string{"email": "nobody-" + uuid.NewString()[:6] + "@test.ru"}); r.Code != 204 {
		t.Fatalf("unknown address must look the same: %d", r.Code)
	}
	if r := other.do("POST", "/auth/password/forgot", map[string]string{"email": ""}); r.Code != 422 {
		t.Fatalf("empty address: %d", r.Code)
	}
	tok := waitMail(t, c, email, "Сброс")
	if r := other.do("POST", "/auth/password/reset", map[string]string{"token": tok, "password": "123"}); r.Code != 422 {
		t.Fatalf("weak password: %d", r.Code)
	}
	if r := other.do("POST", "/auth/password/reset", map[string]string{"token": tok, "password": "совсем-новый-пароль"}); r.Code != 204 {
		t.Fatalf("reset: %d %s", r.Code, r.Body)
	}
	if r := c.do("GET", "/auth/me", nil); !strings.Contains(r.Body, `"user":null`) {
		t.Fatal("old session survived the reset")
	}
	if r := other.do("POST", "/auth/password/reset", map[string]string{"token": tok, "password": "ещё-один-пароль"}); r.Code != 400 {
		t.Fatalf("link used twice: %d", r.Code)
	}
	if r := other.do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword}); r.Code != 401 {
		t.Fatalf("old password: %d", r.Code)
	}
	if r := other.do("POST", "/auth/login", map[string]string{"email": email, "password": "совсем-новый-пароль"}); r.Code != 200 {
		t.Fatalf("new password: %d %s", r.Code, r.Body)
	}
}

func TestLogoutEverywhere(t *testing.T) {
	ts, _ := newTestServer(t)
	a := newClient(t, ts)
	email := a.register()
	b := newSession(t, a, email)
	if r := a.do("POST", "/auth/logout-all", nil); r.Code != 204 {
		t.Fatalf("logout-all: %d", r.Code)
	}
	for _, c := range []*client{a, b} {
		if r := c.do("GET", "/auth/me", nil); !strings.Contains(r.Body, `"user":null`) {
			t.Fatal("a session survived")
		}
	}
}

func TestDeleteAccount(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	email := c.register()
	c.do("POST", "/parties", map[string]any{"kind": "person", "title": "Я", "data": map[string]string{"passport": "4510 1"}})
	if r := c.do("DELETE", "/auth/account", map[string]string{"password": "не тот"}); r.Code != 422 {
		t.Fatalf("wrong password: %d", r.Code)
	}
	if r := c.do("DELETE", "/auth/account", map[string]string{"password": testPassword}); r.Code != 204 {
		t.Fatalf("delete: %d %s", r.Code, r.Body)
	}
	if _, err := s.Store.UserByEmail(context.Background(), email); err == nil {
		t.Fatal("user still exists")
	}
	if r := c.do("GET", "/auth/me", nil); !strings.Contains(r.Body, `"user":null`) {
		t.Fatal("session survived")
	}
	var n int
	_ = s.DB.QueryRow(context.Background(), `SELECT count(*) FROM admin_audit WHERE action = 'user.delete' AND actor_id IS NULL AND details::text NOT LIKE '%@%'`).Scan(&n)
	if n < 1 {
		t.Fatal("no audit entry without the address")
	}

	staff := newClient(t, ts)
	asRole(t, s, staff, store.RoleEditor)
	if r := staff.do("DELETE", "/auth/account", map[string]string{"password": testPassword}); r.Code != 409 {
		t.Fatalf("staff deletes itself: %d", r.Code)
	}
}

func TestMailerRequiredOnServers(t *testing.T) {
	if _, err := newMailer(config.Config{CookieSecure: true}); err == nil {
		t.Fatal("a deployment without SMTP_HOST was accepted")
	}
	if m, err := newMailer(config.Config{}); err != nil || m != nil {
		t.Fatalf("local without SMTP: %v %v", m, err)
	}
	if _, err := newMailer(config.Config{SMTPHost: "smtp.test", SMTPPort: "587", SMTPFrom: "no-reply@dogovor.test", SMTPTLS: "starttls"}); err != nil {
		t.Fatalf("valid SMTP: %v", err)
	}
}
