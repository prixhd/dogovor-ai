package server

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"

	"github.com/dogovor-ai/api/internal/errtrack"
)

type sentTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
}

func (m *sentTransport) Configure(sentry.ClientOptions)        {}
func (m *sentTransport) Flush(time.Duration) bool              { return true }
func (m *sentTransport) FlushWithContext(context.Context) bool { return true }
func (m *sentTransport) Close()                                {}
func (m *sentTransport) SendEvent(e *sentry.Event) {
	m.mu.Lock()
	m.events = append(m.events, e)
	m.mu.Unlock()
}
func (m *sentTransport) count() int { m.mu.Lock(); defer m.mu.Unlock(); return len(m.events) }
func (m *sentTransport) last() *sentry.Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.events[len(m.events)-1]
}

func withTracker(t *testing.T) (func(*Server), *sentTransport) {
	tr := &sentTransport{}
	return func(s *Server) {
		tk, err := errtrack.New(errtrack.Options{DSN: "https://k@errors.example.test/1", Transport: tr})
		if err != nil {
			t.Fatal(err)
		}
		s.Errors = tk
	}, tr
}

func postClientError(t *testing.T, base, origin, ip, body string) int {
	t.Helper()
	req, _ := http.NewRequest(http.MethodPost, base+"/client-errors", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	req.Header.Set("X-Forwarded-For", ip)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

func TestClientErrorIsForwardedCleaned(t *testing.T) {
	mut, tr := withTracker(t)
	ts, s := newTestServer(t, mut)
	body := `{"source":"browser","message":"TypeError for ivan@example.test","stack":"at x","path":"/d/0193c1a2-7a98-70af-aa2a-c1b6cabfd8de?token=SECRET"}`
	if code := postClientError(t, ts.URL, "http://app.test", "10.1.1.1", body); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
	s.Errors.Flush(time.Second)
	if tr.count() != 1 {
		t.Fatalf("events = %d, want 1", tr.count())
	}
	e := tr.last()
	if strings.Contains(e.Message, "ivan@example.test") || e.Tags["path"] != "/d/{id}" {
		t.Fatalf("event = %q %v", e.Message, e.Tags)
	}
}

// Page rendering on the Next.js server reports without an Origin header.
func TestClientErrorFromServerWithoutOrigin(t *testing.T) {
	mut, tr := withTracker(t)
	ts, s := newTestServer(t, mut)
	if code := postClientError(t, ts.URL, "", "10.1.1.2", `{"source":"render","message":"x","path":"/"}`); code != http.StatusNoContent {
		t.Fatalf("status = %d", code)
	}
	s.Errors.Flush(time.Second)
	if tr.count() != 1 || tr.last().Tags["source"] != "render" {
		t.Fatalf("events = %d", tr.count())
	}
}

func TestClientErrorRejectsForeignSiteBigBodyAndFlood(t *testing.T) {
	mut, tr := withTracker(t)
	ts, s := newTestServer(t, mut)
	if code := postClientError(t, ts.URL, "https://evil.example", "10.1.1.3", `{"message":"x"}`); code != http.StatusForbidden {
		t.Fatalf("foreign origin: status = %d, want 403", code)
	}
	big := `{"message":"` + strings.Repeat("a", 20000) + `"}`
	if code := postClientError(t, ts.URL, "http://app.test", "10.1.1.4", big); code != http.StatusRequestEntityTooLarge && code != http.StatusBadRequest {
		t.Fatalf("big body: status = %d", code)
	}
	if code := postClientError(t, ts.URL, "http://app.test", "10.1.1.5", `{"message":""}`); code != http.StatusBadRequest {
		t.Fatalf("empty message: status = %d, want 400", code)
	}
	limited := 0
	for i := 0; i < 40; i++ {
		if postClientError(t, ts.URL, "http://app.test", "10.1.1.6", `{"message":"flood"}`) == http.StatusTooManyRequests {
			limited++
		}
	}
	if limited == 0 {
		t.Fatal("40 reports a minute from one address were all accepted")
	}
	s.Errors.Flush(time.Second)
	if tr.count() > clientErrorsPerMinute {
		t.Fatalf("events = %d, want at most %d", tr.count(), clientErrorsPerMinute)
	}
}

// Without GlitchTip configured the endpoint accepts and drops reports.
func TestClientErrorWithoutTracker(t *testing.T) {
	ts, _ := newTestServer(t)
	if code := postClientError(t, ts.URL, "http://app.test", "10.1.1.7", `{"message":"x"}`); code != http.StatusNoContent {
		t.Fatalf("status = %d, want 204", code)
	}
}
