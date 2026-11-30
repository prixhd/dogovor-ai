// Package errtrack sends server and site errors to GlitchTip (the Sentry
// protocol) without personal data, and posts new kinds of errors to the
// Telegram alert group. With no DSN it is disabled: every method of a nil
// *Tracker is a no-op, so development and tests send nothing.
package errtrack

import (
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/go-chi/chi/v5"

	"github.com/dogovor-ai/api/internal/ai"
	"github.com/dogovor-ai/api/internal/httpx"
)

const (
	maxMessage  = 1000
	maxStack    = 4096
	noticeEvery = time.Hour
)

// Options configures the tracker.
type Options struct {
	DSN         string
	Environment string
	Release     string
	// Transport replaces delivery in tests.
	Transport sentry.Transport
	// Notify posts a short text to the alert group (Telegram); optional.
	Notify func(text string)
}

// Tracker captures errors. A nil *Tracker does nothing.
type Tracker struct {
	hub    *sentry.Hub
	notify func(string)
	now    func() time.Time

	mu   sync.Mutex
	seen map[string]time.Time // kind of error → last notice
}

// New returns nil (disabled) without a DSN.
func New(o Options) (*Tracker, error) {
	if o.DSN == "" {
		return nil, nil
	}
	client, err := sentry.NewClient(sentry.ClientOptions{
		Dsn:              o.DSN,
		Environment:      o.Environment,
		Release:          o.Release,
		Transport:        o.Transport,
		AttachStacktrace: true,
		// The guarantee against personal data is Scrub, run on every event
		// whatever the SDK collected; no HTTP integration attaches requests.
		BeforeSend: func(e *sentry.Event, _ *sentry.EventHint) *sentry.Event { return Scrub(e) },
	})
	if err != nil {
		return nil, fmt.Errorf("errtrack: %w", err)
	}
	return &Tracker{
		hub:    sentry.NewHub(client, sentry.NewScope()),
		notify: o.Notify,
		now:    time.Now,
		seen:   map[string]time.Time{},
	}, nil
}

// Scrub removes everything personal from an event before it leaves the
// server: the request (body, cookies, headers, query, address), the user,
// breadcrumbs; identifiers in texts are masked.
func Scrub(e *sentry.Event) *sentry.Event {
	e.Request = nil
	e.User = sentry.User{}
	e.Breadcrumbs = nil
	e.ServerName = ""
	e.Message = clean(e.Message, maxMessage)
	for i := range e.Exception {
		e.Exception[i].Value = clean(e.Exception[i].Value, maxMessage)
	}
	for _, c := range e.Contexts {
		for k, v := range c {
			if s, ok := v.(string); ok {
				c[k] = clean(s, maxStack)
			}
		}
	}
	return e
}

var uuidRe = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

// clean masks personal identifiers and ids, then cuts to max bytes.
func clean(s string, max int) string {
	s = uuidRe.ReplaceAllString(ai.MaskPII(s), "{id}")
	if len(s) > max {
		s = strings.ToValidUTF8(s[:max], "")
	}
	return s
}

// cleanPath keeps only the path of an address, with ids replaced.
func cleanPath(raw string) string {
	p := raw
	if u, err := url.Parse(raw); err == nil {
		p = u.Path
	} else if i := strings.IndexAny(p, "?#"); i >= 0 {
		p = p[:i]
	}
	if p == "" {
		p = "/"
	}
	return clean(p, 300)
}

// ---------- server errors ----------

type reporter interface{ reportError(error) }

// Report attaches the error behind a 500 answer to the response, so the
// middleware can send it with the route. Safe without the middleware.
func Report(w http.ResponseWriter, err error) {
	for w != nil {
		if r, ok := w.(reporter); ok {
			r.reportError(err)
			return
		}
		u, ok := w.(interface{ Unwrap() http.ResponseWriter })
		if !ok {
			return
		}
		w = u.Unwrap()
	}
}

// recWriter notes the status and the reported error; it keeps Flush and
// Unwrap so streamed answers work through it.
type recWriter struct {
	http.ResponseWriter
	status int
	err    error
}

func (w *recWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *recWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *recWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *recWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
func (w *recWriter) reportError(err error)       { w.err = err }

// Middleware sends panics and reported 500 errors. A panic answers 500.
func (t *Tracker) Middleware(next http.Handler) http.Handler {
	if t == nil {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rw := &recWriter{ResponseWriter: w}
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler {
					panic(v) // deliberate abort, not an error
				}
				t.captureServer(fmt.Errorf("panic: %v", v), r, "panic")
				if rw.status == 0 {
					httpx.Error(rw, http.StatusInternalServerError, "internal", "Внутренняя ошибка. Попробуйте ещё раз")
				}
				return
			}
			if rw.status >= 500 && rw.err != nil {
				t.captureServer(rw.err, r, kindOf(rw.err))
			}
		}()
		next.ServeHTTP(rw, r)
	})
}

// kindOf names the innermost error type, for grouping notices.
func kindOf(err error) string {
	for {
		u := errors.Unwrap(err)
		if u == nil {
			return fmt.Sprintf("%T", err)
		}
		err = u
	}
}

func route(r *http.Request) string {
	pattern := ""
	if rc := chi.RouteContext(r.Context()); rc != nil {
		pattern = rc.RoutePattern()
	}
	if pattern == "" {
		pattern = cleanPath(r.URL.Path)
	}
	return r.Method + " " + pattern
}

func (t *Tracker) captureServer(err error, r *http.Request, kind string) {
	rt := route(r)
	hub := t.hub.Clone()
	hub.WithScope(func(s *sentry.Scope) {
		s.SetTag("route", rt)
		s.SetTag("source", "api")
		hub.CaptureException(err)
	})
	t.noticeOnce(rt+" "+kind, fmt.Sprintf("%s — %s", rt, clean(err.Error(), 200)))
}

// ---------- site errors ----------

// ClientEvent is an error from the site: the browser or page rendering.
type ClientEvent struct {
	Source  string // "browser" or "render"
	Message string
	Stack   string
	Path    string
}

// CaptureClient sends a cleaned site error.
func (t *Tracker) CaptureClient(c ClientEvent) {
	if t == nil {
		return
	}
	src := "browser"
	if c.Source == "render" {
		src = "render"
	}
	path := cleanPath(c.Path)
	msg := clean(c.Message, maxMessage)
	hub := t.hub.Clone()
	hub.WithScope(func(s *sentry.Scope) {
		s.SetTag("source", src)
		s.SetTag("path", path)
		s.SetContext("site", sentry.Context{"stack": clean(c.Stack, maxStack)})
		hub.CaptureEvent(&sentry.Event{Message: msg, Level: sentry.LevelError})
	})
	first := msg
	if len(first) > 80 {
		first = strings.ToValidUTF8(first[:80], "")
	}
	t.noticeOnce("site "+src+" "+path+" "+first, fmt.Sprintf("сайт (%s) %s — %s", src, path, clean(msg, 200)))
}

// ---------- notices ----------

// noticeOnce posts to the alert group at most once an hour per kind.
func (t *Tracker) noticeOnce(kind, text string) {
	if t.notify == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	last, ok := t.seen[kind]
	if ok && now.Sub(last) < noticeEvery {
		t.mu.Unlock()
		return
	}
	t.seen[kind] = now
	if len(t.seen) > 1000 { // forget old kinds: memory stays bounded
		for k, at := range t.seen {
			if now.Sub(at) >= noticeEvery {
				delete(t.seen, k)
			}
		}
	}
	t.mu.Unlock()
	t.notify("🐞 Ошибка на сайте договор.ai: " + text + ". Подробности в GlitchTip.")
}

// Flush waits for queued events (at shutdown).
func (t *Tracker) Flush(timeout time.Duration) {
	if t == nil {
		return
	}
	t.hub.Flush(timeout)
}

// Telegram returns a notifier that posts to the alert group in the
// background, or nil when the bot or chat is not set. base is the API
// address ("" = api.telegram.org). The token is never logged: errors from
// the HTTP client contain the URL, so only the status or "request failed"
// is written.
func Telegram(token, chatID, base string, log *slog.Logger) func(string) {
	if token == "" || chatID == "" {
		return nil
	}
	if base == "" {
		base = "https://api.telegram.org"
	}
	client := &http.Client{Timeout: 10 * time.Second}
	endpoint := base + "/bot" + token + "/sendMessage"
	return func(text string) {
		go func() {
			resp, err := client.PostForm(endpoint, url.Values{"chat_id": {chatID}, "text": {text}})
			if err != nil {
				if log != nil {
					log.Warn("telegram notice not sent: request failed")
				}
				return
			}
			_ = resp.Body.Close()
			if resp.StatusCode != http.StatusOK && log != nil {
				log.Warn("telegram notice not sent", "status", resp.StatusCode)
			}
		}()
	}
}
