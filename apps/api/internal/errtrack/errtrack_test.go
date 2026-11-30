package errtrack

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"
)

// memTransport keeps sent events instead of delivering them.
type memTransport struct {
	mu     sync.Mutex
	events []*sentry.Event
}

func (m *memTransport) Configure(sentry.ClientOptions)        {}
func (m *memTransport) Flush(time.Duration) bool              { return true }
func (m *memTransport) FlushWithContext(context.Context) bool { return true }
func (m *memTransport) Close()                                {}
func (m *memTransport) SendEvent(e *sentry.Event) {
	m.mu.Lock()
	m.events = append(m.events, e)
	m.mu.Unlock()
}
func (m *memTransport) all() []*sentry.Event {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]*sentry.Event(nil), m.events...)
}

type notes struct {
	mu   sync.Mutex
	sent []string
}

func (n *notes) add(s string) { n.mu.Lock(); n.sent = append(n.sent, s); n.mu.Unlock() }
func (n *notes) all() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.sent...)
}

func newTest(t *testing.T) (*Tracker, *memTransport, *notes, *time.Time) {
	t.Helper()
	tr := &memTransport{}
	n := &notes{}
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	tk, err := New(Options{DSN: "https://key@errors.example.test/1", Environment: "test", Transport: tr, Notify: n.add})
	if err != nil {
		t.Fatal(err)
	}
	tk.now = func() time.Time { return now }
	return tk, tr, n, &now
}

// eventText is everything in an event that could leak personal data.
func eventText(e *sentry.Event) string {
	var b strings.Builder
	b.WriteString(e.Message)
	for _, ex := range e.Exception {
		b.WriteString(" " + ex.Type + " " + ex.Value)
	}
	if e.Request != nil {
		b.WriteString(" " + e.Request.URL + " " + e.Request.QueryString + " " + e.Request.Data + " " + e.Request.Cookies)
		for k, v := range e.Request.Headers {
			b.WriteString(" " + k + "=" + v)
		}
	}
	b.WriteString(" " + e.User.Email + " " + e.User.IPAddress + " " + e.User.ID)
	for k, v := range e.Tags {
		b.WriteString(" " + k + "=" + v)
	}
	for name, c := range e.Contexts {
		for k, v := range c {
			b.WriteString(" " + name + "." + k + "=" + toString(v))
		}
	}
	return b.String()
}

func toString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

const secretBody = `{"passport":"4510 123456","email":"ivan@example.test"}`

// router with one failing route, like the API's.
func router(tk *Tracker, h http.HandlerFunc) http.Handler {
	r := chi.NewRouter()
	r.Use(tk.Middleware)
	r.Post("/documents/{id}", h)
	return r
}

func failingRequest() *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/documents/0193c1a2-7a98-70af-aa2a-c1b6cabfd8de?token=SECRET", strings.NewReader(secretBody))
	req.Header.Set("Cookie", "session=SECRET-SESSION")
	req.Header.Set("Authorization", "Bearer SECRET-TOKEN")
	req.Header.Set("X-Forwarded-For", "6.6.6.6")
	return req
}

// A 500 reported through Report reaches GlitchTip with the route template
// and a masked message, and nothing from the request.
func TestServerErrorIsSentWithoutPersonalData(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		Report(w, errors.New("save failed for ivan@example.test, passport 4510 123456"))
		w.WriteHeader(http.StatusInternalServerError)
	})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, failingRequest())
	tk.Flush(time.Second)

	ev := tr.all()
	if len(ev) != 1 {
		t.Fatalf("events = %d, want 1", len(ev))
	}
	text := eventText(ev[0])
	for _, leak := range []string{"ivan@example.test", "4510 123456", "SECRET", "6.6.6.6", "0193c1a2"} {
		if strings.Contains(text, leak) {
			t.Errorf("event leaks %q: %s", leak, text)
		}
	}
	if ev[0].Tags["route"] != "POST /documents/{id}" {
		t.Errorf("route tag = %q", ev[0].Tags["route"])
	}
	if !strings.Contains(text, "[почта скрыта]") {
		t.Errorf("message not masked: %s", text)
	}
}

// Errors the user caused (4xx) and successful answers are not sent.
func TestClientErrorsAndSuccessAreNotSent(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusUnprocessableEntity) })
	h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	tk.Flush(time.Second)
	if n := len(tr.all()); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
}

// A panic is reported, the client gets 500, and the server keeps running.
func TestPanicIsReportedAndAnswered500(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) { panic("boom for ivan@example.test") })
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, failingRequest())
	tk.Flush(time.Second)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want 500", rec.Code)
	}
	ev := tr.all()
	if len(ev) != 1 || strings.Contains(eventText(ev[0]), "ivan@example.test") {
		t.Fatalf("panic event: %d events, %v", len(ev), ev)
	}
}

// http.ErrAbortHandler is how handlers abort a response on purpose: not an error.
func TestAbortHandlerIsNotReported(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) { panic(http.ErrAbortHandler) })
	func() {
		defer func() { _ = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	}()
	tk.Flush(time.Second)
	if n := len(tr.all()); n != 0 {
		t.Fatalf("events = %d, want 0", n)
	}
}

// AI answers stream: the wrapped writer must still flush.
func TestMiddlewareKeepsFlushing(t *testing.T) {
	tk, _, _, _ := newTest(t)
	flushed := false
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		if err := http.NewResponseController(w).Flush(); err == nil {
			flushed = true
		}
	})
	h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	if !flushed {
		t.Fatal("ResponseController could not flush through the middleware")
	}
}

// Telegram hears about a new kind of error once an hour, not on every repeat.
func TestTelegramNoticeOncePerHourPerKind(t *testing.T) {
	tk, _, n, now := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		Report(w, errors.New("db down"))
		w.WriteHeader(http.StatusInternalServerError)
	})
	for i := 0; i < 5; i++ {
		h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	}
	if got := len(n.all()); got != 1 {
		t.Fatalf("notices = %d, want 1", got)
	}
	msg := n.all()[0]
	if !strings.Contains(msg, "POST /documents/{id}") || strings.Contains(msg, "0193c1a2") || strings.Contains(msg, "db down") {
		t.Fatalf("notice = %q (route and kind only, no error text)", msg)
	}
	*now = now.Add(61 * time.Minute)
	h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	if got := len(n.all()); got != 2 {
		t.Fatalf("after an hour: notices = %d, want 2", got)
	}
}

// Errors from the site (browser, page rendering) arrive cleaned.
func TestClientEventIsCleaned(t *testing.T) {
	tk, tr, n, _ := newTest(t)
	tk.CaptureClient(ClientEvent{
		Source:  "browser",
		Message: "TypeError: x is undefined (user ivan@example.test)",
		Stack:   strings.Repeat("at render (page.tsx:10)\n", 1000),
		Path:    "/d/0193c1a2-7a98-70af-aa2a-c1b6cabfd8de?token=SECRET",
	})
	tk.Flush(time.Second)
	ev := tr.all()
	if len(ev) != 1 {
		t.Fatalf("events = %d, want 1", len(ev))
	}
	text := eventText(ev[0])
	for _, leak := range []string{"ivan@example.test", "SECRET", "0193c1a2"} {
		if strings.Contains(text, leak) {
			t.Errorf("client event leaks %q", leak)
		}
	}
	if ev[0].Tags["path"] != "/d/{id}" || ev[0].Tags["source"] != "browser" {
		t.Errorf("tags = %v", ev[0].Tags)
	}
	if s := toString(ev[0].Contexts["site"]["stack"]); s == "" || len(s) > maxStack {
		t.Errorf("stack is %d bytes, want at most %d", len(s), maxStack)
	}
	if len(n.all()) != 1 {
		t.Errorf("a new client error should be noticed once")
	}
	if strings.Contains(n.all()[0], "TypeError") {
		t.Errorf("site notice carries the error text: %q", n.all()[0])
	}
}

// Site errors are reported by anyone: different texts on one page are one
// kind for notices, and notices overall are capped per hour.
func TestSiteNoticesCannotFloodTelegram(t *testing.T) {
	tk, _, n, now := newTest(t)
	for i := 0; i < 50; i++ {
		tk.CaptureClient(ClientEvent{Message: fmt.Sprintf("spam %d", i), Path: "/"})
	}
	if got := len(n.all()); got != 1 {
		t.Fatalf("same page, new texts: notices = %d, want 1", got)
	}
	for i := 0; i < 50; i++ {
		tk.CaptureClient(ClientEvent{Message: "x", Path: fmt.Sprintf("/p%d", i)})
	}
	if got := len(n.all()); got != maxNoticesPerHour {
		t.Fatalf("many pages: notices = %d, want the cap %d", got, maxNoticesPerHour)
	}
	*now = now.Add(61 * time.Minute)
	tk.CaptureClient(ClientEvent{Message: "x", Path: "/new"})
	last := n.all()[len(n.all())-1]
	if !strings.Contains(last, "пропущено") {
		t.Fatalf("first notice of the next hour should say how many were skipped: %q", last)
	}
}

// Site errors sent to GlitchTip are capped per process, whatever the IP.
func TestClientEventsCappedGlobally(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	for i := 0; i < maxClientEventsPerHour+50; i++ {
		tk.CaptureClient(ClientEvent{Message: fmt.Sprintf("e%d", i), Path: "/"})
	}
	tk.Flush(time.Second)
	if got := len(tr.all()); got != maxClientEventsPerHour {
		t.Fatalf("events = %d, want the cap %d", got, maxClientEventsPerHour)
	}
}

// Browser messages may quote user input (JSON.parse quotes what it parsed):
// quoted fragments are hidden.
func TestClientMessageHidesQuotedText(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	tk.CaptureClient(ClientEvent{Message: `SyntaxError: Unexpected token 'И', "Иванов Иван Иванович" is not valid JSON`, Path: "/"})
	tk.Flush(time.Second)
	m := tr.all()[0].Message
	if strings.Contains(m, "Иванов") || !strings.Contains(m, "SyntaxError") {
		t.Fatalf("message = %q", m)
	}
}

// The path tag fits GlitchTip's 200-character tag limit.
func TestPathTagFitsLimit(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	tk.CaptureClient(ClientEvent{Message: "x", Path: "/" + strings.Repeat("a", 500)})
	tk.Flush(time.Second)
	if l := len(tr.all()[0].Tags["path"]); l > 200 {
		t.Fatalf("path tag is %d characters", l)
	}
}

// A panic in the middle of a streamed answer must not look like a finished
// one: the connection is aborted (and the panic still reported).
func TestPanicAfterHeadersAbortsResponse(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("data: part\n\n"))
		panic("stream broke")
	})
	var got any
	func() {
		defer func() { got = recover() }()
		h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	}()
	if got != http.ErrAbortHandler {
		t.Fatalf("recovered %v, want http.ErrAbortHandler", got)
	}
	tk.Flush(time.Second)
	if len(tr.all()) != 1 {
		t.Fatalf("events = %d, want 1", len(tr.all()))
	}
}

// An internal error reported after streaming started is still sent.
func TestErrorAfterStreamStartIsSent(t *testing.T) {
	tk, tr, _, _ := newTest(t)
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		Report(w, errors.New("model connection lost"))
	})
	h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	tk.Flush(time.Second)
	if len(tr.all()) != 1 {
		t.Fatalf("events = %d, want 1", len(tr.all()))
	}
}

// Without a DSN nothing is set up and every method is a safe no-op.
func TestDisabledTrackerIsNoop(t *testing.T) {
	tk, err := New(Options{})
	if err != nil || tk != nil {
		t.Fatalf("New without DSN = %v, %v; want nil, nil", tk, err)
	}
	h := router(tk, func(w http.ResponseWriter, r *http.Request) {
		Report(w, errors.New("x"))
		w.WriteHeader(http.StatusInternalServerError)
	})
	h.ServeHTTP(httptest.NewRecorder(), failingRequest())
	tk.CaptureClient(ClientEvent{Message: "x"})
	tk.Flush(time.Millisecond)
}

func TestCleanPath(t *testing.T) {
	for in, want := range map[string]string{
		"/d/0193c1a2-7a98-70af-aa2a-c1b6cabfd8de":           "/d/{id}",
		"/c/arenda-kvartiry?x=1#top":                        "/c/arenda-kvartiry",
		"/check/0193C1A2-7A98-70AF-AA2A-C1B6CABFD8DE/x":     "/check/{id}/x",
		"https://evil.example/d/1?token=a":                  "/d/1",
		"":                                                  "/",
		"/reset-password?token=abc&email=ivan@example.test": "/reset-password",
	} {
		if got := cleanPath(in); got != want {
			t.Errorf("cleanPath(%q) = %q, want %q", in, got, want)
		}
	}
}

// A malformed DSN is an error the caller can see (the server then starts
// without error collection instead of failing).
func TestMalformedDSNIsAnError(t *testing.T) {
	if tk, err := New(Options{DSN: "http://@glitchtip:8000/1"}); err == nil || tk != nil {
		t.Fatalf("New = %v, %v; want nil and an error", tk, err)
	}
}
