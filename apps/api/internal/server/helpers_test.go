package server

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/mfa"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/testutil"
)

// newTestServer starts the full router against the test database.
func newTestServer(t *testing.T, mutate ...func(*Server)) (*httptest.Server, *Server) {
	t.Helper()
	pool := testutil.DB(t)
	cfg := config.Config{AppURL: "http://app.test", TrustProxy: true, ProxyHops: 1, LLMProvider: "stub", AIGuestLimit: 3, AIUserLimit: 5, AIGlobalLimit: 1000, RegisterPerHour: 10, LoginPerIP: 30, SupportGuestPerHour: 5,
		KnowledgeDir: filepath.Join("..", "..", "..", "..", "knowledge")}
	s := &Server{Cfg: cfg, DB: pool, Store: store.New(pool).WithCipher(testutil.DataBox(t)), Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Yandex: defaultYandex, MFA: testSealer(t), Mailer: &mail.Memory{}}
	s.Templates = NewTemplateService(s.Store, s.Log)
	if _, err := s.Templates.Seed(context.Background(), repoTemplates); err != nil {
		t.Fatal(err)
	}
	if err := s.Templates.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	s.AI.Provider = ai.Stub{}
	// The daily AI counter is shared by every test server (and make ai-eval)
	// in the test database: the ceiling starts from what is already used, so
	// earlier runs never trip the global limit. Tests of the limit set their own.
	if used, err := s.Store.UsedDaily(context.Background(), "global", "ai"); err == nil {
		s.Cfg.AIGlobalLimit = used + 1000
	}
	for _, m := range mutate {
		m(s)
	}
	if err := s.initAI(); err != nil {
		t.Fatal(err)
	}
	if err := s.initCalc(); err != nil {
		t.Fatal(err)
	}
	// Its own email queue: test servers share the test database, and one
	// server's senders must not send another's emails.
	s.useMailQueue("test-" + uuid.NewString()[:8])
	mailCtx, stopMail := context.WithCancel(context.Background())
	mailDone := make(chan struct{})
	go func() { s.RunMail(mailCtx); close(mailDone) }()
	t.Cleanup(func() {
		stopMail()
		<-mailDone
		_, _ = pool.Exec(context.Background(), `DELETE FROM mail_jobs WHERE queue = $1`, s.mailQueue)
	})
	ts := httptest.NewServer(s.Router())
	t.Cleanup(ts.Close)
	mailers.Store(ts.URL, s.Mailer)
	t.Cleanup(func() { mailers.Delete(ts.URL) })
	return ts, s
}

// client is a browser-like test client with cookies and CSRF header.
type client struct {
	t    *testing.T
	base string
	http *http.Client
	ip   string
	// enrol caches the emailed 2FA enrolment token (mfaToken).
	enrol string
}

// mfaToken asks for the 2FA enrolment link by email, as a staff member
// would, and returns its token (once per client: asking again replaces it).
func (c *client) mfaToken() string {
	c.t.Helper()
	if c.enrol != "" {
		return c.enrol
	}
	var me struct{ User struct{ Email string } }
	c.do("GET", "/auth/me", nil).JSON(c.t, &me)
	v, _ := mailers.Load(c.base)
	box := v.(*mail.Memory)
	before := len(box.All(me.User.Email))
	if r := c.do("POST", "/auth/mfa/link", nil); r.Code != 204 {
		c.t.Fatalf("mfa link: %d %s", r.Code, r.Body)
	}
	// Wait for this request's email, not an earlier (spent) link.
	for i := 0; i < 250; i++ {
		if all := box.All(me.User.Email); len(all) > before && strings.Contains(all[len(all)-1].Subject, "двухфакторного") {
			c.enrol = tokenIn(c.t, all[len(all)-1])
			return c.enrol
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatalf("no 2FA link email to %s", me.User.Email)
	return ""
}

func newClient(t *testing.T, ts *httptest.Server) *client {
	jar, _ := cookiejar.New(nil)
	return &client{t: t, base: ts.URL, http: &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, ip: fmt.Sprintf("10.%d.%d.%d", rand.IntN(250), rand.IntN(250), rand.IntN(250)+1)}
}

func (c *client) csrf() string {
	req, _ := http.NewRequest("GET", c.base, nil)
	for _, ck := range c.http.Jar.Cookies(req.URL) {
		if ck.Name == csrfCookie {
			return ck.Value
		}
	}
	return ""
}

type resp struct {
	Code   int
	Body   string
	Header http.Header
}

func (r resp) JSON(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(r.Body), v); err != nil {
		t.Fatalf("json: %v: %s", err, r.Body)
	}
}

// do follows the same preview/confirmation workflow as the browser for AI tasks.
// Tests of missing approval call doRaw explicitly.
func (c *client) do(method, path string, body any, headers ...string) resp {
	c.t.Helper()
	switch path {
	case "/ai/chat", "/ai/draft", "/ai/edit", "/ai/prefill", "/ai/extract":
		if method == "POST" && body != nil {
			encoded, err := json.Marshal(body)
			var payload map[string]any
			if err == nil && json.Unmarshal(encoded, &payload) == nil && payload != nil {
				_, previewSet := payload["privacyPreview"]
				_, reviewSet := payload["privacyReview"]
				if !previewSet && !reviewSet {
					payload["privacyPreview"] = true
					preview := c.doRaw(method, path, payload, headers...)
					var prepared struct {
						PrivacyPreview bool            `json:"privacyPreview"`
						Parts          json.RawMessage `json:"parts"`
					}
					if preview.Code != 200 || json.Unmarshal([]byte(preview.Body), &prepared) != nil || !prepared.PrivacyPreview {
						return preview
					}
					delete(payload, "privacyPreview")
					payload["privacyReview"] = map[string]any{"confirmed": true, "parts": prepared.Parts}
					return c.doRaw(method, path, payload, headers...)
				}
			}
		}
	}
	return c.doRaw(method, path, body, headers...)
}

func (c *client) doRaw(method, path string, body any, headers ...string) resp {
	c.t.Helper()
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = strings.NewReader(string(b))
	}
	req, _ := http.NewRequest(method, c.base+path, rd)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", c.csrf())
	req.Header.Set("X-Forwarded-For", c.ip)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return resp{res.StatusCode, string(b), res.Header}
}

func uniqueEmail() string { return "u" + uuid.NewString()[:8] + "@test.ru" }

// register signs up a new user and confirms the address through the link
// from the confirmation email, as a person would.
func (c *client) register() string {
	c.t.Helper()
	email := c.registerUnverified()
	c.confirmEmail(email)
	return email
}

// registerUnverified signs up without confirming the address.
func (c *client) registerUnverified() string {
	c.t.Helper()
	email := uniqueEmail()
	r := c.do("POST", "/auth/register", map[string]any{"email": email, "password": testPassword, "name": "Тест", "consent": true})
	if r.Code != http.StatusAccepted {
		c.t.Fatalf("register: %d %s", r.Code, r.Body)
	}
	// Sign-up starts no session (09.12): sign in with the password.
	if r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": testPassword}); r.Code != 200 {
		c.t.Fatalf("login after register: %d %s", r.Code, r.Body)
	}
	return email
}

// mailTo returns the latest email the test server sent to an address.
func (c *client) mailTo(to string) mail.Message {
	c.t.Helper()
	v, ok := mailers.Load(c.base)
	if !ok {
		c.t.Fatal("no test mailer for this server")
	}
	// Emails go out in the background: wait a little for them.
	for i := 0; i < 250; i++ {
		if m, ok := v.(*mail.Memory).Last(to); ok {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatalf("no email to %s", to)
	return mail.Message{}
}

// mailWith waits for an email to an address whose subject contains part.
func (c *client) mailWith(to, part string) mail.Message {
	c.t.Helper()
	v, _ := mailers.Load(c.base)
	for i := 0; i < 250; i++ {
		if m, ok := v.(*mail.Memory).Last(to); ok && strings.Contains(m.Subject, part) {
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.t.Fatalf("no email %q to %s", part, to)
	return mail.Message{}
}

// tokenIn extracts the token of the link in an email.
func tokenIn(t *testing.T, m mail.Message) string {
	t.Helper()
	i := strings.Index(m.Text, "token=")
	if i < 0 {
		t.Fatalf("no link in: %s", m.Text)
	}
	tok := m.Text[i+6:]
	if j := strings.IndexAny(tok, " \n"); j >= 0 {
		tok = tok[:j]
	}
	return tok
}

func (c *client) confirmEmail(email string) {
	c.t.Helper()
	if r := c.do("POST", "/auth/verify", map[string]string{"token": tokenIn(c.t, c.mailTo(email))}); r.Code != 200 {
		c.t.Fatalf("verify: %d %s", r.Code, r.Body)
	}
}

// mailers maps a test server URL to its in-memory mailer.
var mailers sync.Map

// testMFAKey is a fixed key for tests only.
const testMFAKey = "dGVzdC1vbmx5LWtleS1mb3ItMmZhLXRlc3RzLTMyYiE="

func testSealer(t *testing.T) *mfa.Sealer {
	t.Helper()
	sl, err := mfa.NewSealer(testMFAKey)
	if err != nil {
		t.Fatal(err)
	}
	return sl
}
