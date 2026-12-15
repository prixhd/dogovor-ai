// Package errtrack sends server and site errors to GlitchTip (the Sentry
// protocol) without personal data, and posts new kinds of errors to the
// Telegram alert group. With no DSN it is disabled: every method of a nil
// *Tracker is a no-op, so development and tests send nothing.
package errtrack

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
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
	// Caps against floods: /client-errors is open to anyone, so neither the
	// alert group nor GlitchTip's database may grow with what a sender wants.
	maxNoticesPerHour      = 5
	maxClientEventsPerHour = 300
	maxKinds               = 1000
	maxTag                 = 200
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
	// Claim, if set, is a check shared by all API instances: it says whether
	// this instance may take one of limit hits on key in window. With it a
	// notice goes out once for all servers, not once per server. Optional.
	Claim func(key string, limit int, window time.Duration) bool
}

// Tracker captures errors. A nil *Tracker does nothing.
type Tracker struct {
	hub    *sentry.Hub
	notify func(string)
	claim  func(key string, limit int, window time.Duration) bool
	now    func() time.Time

	// pending counts notices being checked and sent in the background.
	pending sync.WaitGroup

	mu   sync.Mutex
	seen map[string]time.Time // kind of error → last notice

	window       time.Time // start of the current hour of caps
	notices      int       // notices posted in this window
	skipped      int       // notices held back by the cap in the previous window(s)
	clientEvents int       // site errors sent in this window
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
		claim:  o.Claim,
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
				if rw.status != 0 {
					// Headers (part of a stream) are out: abort the connection so
					// the client does not take a cut answer for a whole one.
					panic(http.ErrAbortHandler)
				}
				httpx.Error(rw, http.StatusInternalServerError, "internal", "Внутренняя ошибка. Попробуйте ещё раз")
				return
			}
			// s.fail reports only internal errors: send it even when it came
			// after a streamed answer had started (status already 200).
			if rw.err != nil {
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
	// The notice names the route and the kind of error, never its text: the
	// alert group is a third-party service, and texts may carry user data.
	t.noticeOnce(rt+" "+kind, fmt.Sprintf("%s (%s)", rt, kind))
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
	if !t.takeClientEvent() {
		return
	}
	path := cleanPath(c.Path)
	if len(path) > maxTag {
		path = strings.ToValidUTF8(path[:maxTag], "")
	}
	msg := clean(hideQuoted(c.Message), maxMessage)
	hub := t.hub.Clone()
	hub.WithScope(func(s *sentry.Scope) {
		s.SetTag("source", src)
		s.SetTag("path", path)
		s.SetContext("site", sentry.Context{"stack": clean(hideQuoted(c.Stack), maxStack)})
		hub.CaptureEvent(&sentry.Event{Message: msg, Level: sentry.LevelError})
	})
	// Kind = source and page only: the text is the sender's to choose.
	t.noticeOnce("site "+src+" "+path, fmt.Sprintf("сайт (%s) %s", src, path))
}

// quotedRe finds quoted fragments: browser messages quote user input
// (JSON.parse shows what it failed to parse).
var quotedRe = regexp.MustCompile(`"[^"]*"|'[^']{2,}'|«[^»]*»|“[^”]*”`)

func hideQuoted(s string) string { return quotedRe.ReplaceAllString(s, "[текст скрыт]") }

// rollWindow starts a new hour of caps when the current one is over.
// Called with t.mu held.
func (t *Tracker) rollWindow(now time.Time) {
	if now.Sub(t.window) >= noticeEvery {
		t.window = now
		t.notices = 0
		t.clientEvents = 0
	}
}

// takeClientEvent counts a site error against the hourly cap.
func (t *Tracker) takeClientEvent() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.rollWindow(t.now())
	if t.clientEvents >= maxClientEventsPerHour {
		return false
	}
	t.clientEvents++
	return true
}

// ---------- notices ----------

// noticeOnce posts to the alert group at most once an hour per kind and at
// most maxNoticesPerHour in all; what the cap held back is counted and
// mentioned in the first notice of the next hour. With a shared claim both
// limits hold for all servers together; the check in memory comes first, so
// the database is asked only when this server would post.
func (t *Tracker) noticeOnce(kind, text string) {
	if t.notify == nil {
		return
	}
	now := t.now()
	t.mu.Lock()
	t.rollWindow(now)
	if last, ok := t.seen[kind]; ok && now.Sub(last) < noticeEvery {
		t.mu.Unlock()
		return
	}
	if len(t.seen) >= maxKinds { // forget old kinds; if all are fresh, stop adding
		for k, at := range t.seen {
			if now.Sub(at) >= noticeEvery {
				delete(t.seen, k)
			}
		}
	}
	if t.notices >= maxNoticesPerHour || len(t.seen) >= maxKinds {
		t.skipped++
		t.mu.Unlock()
		return
	}
	// Reserve before the shared check, which runs without the lock (it may be
	// a database query): a burst of the same error asks it once, and a kind
	// another server has posted is not asked about again within the hour.
	t.seen[kind] = now
	t.notices++
	t.mu.Unlock()
	if t.claim == nil {
		t.post(text)
		return
	}
	// The shared check queries the database: never on the failing request's
	// time (a slow database is when errors come in).
	t.pending.Add(1)
	go func() {
		defer t.pending.Done()
		// The kind may carry a path sent by the browser: the key kept in the
		// database names it by a hash.
		if !t.claim("notice:"+kindKey(kind), 1, noticeEvery) {
			t.unreserve(false)
			return
		}
		if !t.claim("notices", maxNoticesPerHour, noticeEvery) {
			t.unreserve(true)
			return
		}
		t.post(text)
	}()
}

// post sends a reserved notice, with the count the cap held back.
func (t *Tracker) post(text string) {
	t.mu.Lock()
	skipped := t.skipped
	t.skipped = 0
	t.mu.Unlock()
	msg := "🐞 Ошибка на сайте договор.ai: " + text + ". Подробности в GlitchTip."
	if skipped > 0 {
		msg += fmt.Sprintf(" (за прошлый час пропущено сообщений: %d)", skipped)
	}
	t.notify(msg)
}

// kindKey names a kind of error by a short hash.
func kindKey(kind string) string {
	sum := sha256.Sum256([]byte(kind))
	return hex.EncodeToString(sum[:8])
}

// waitNotices waits for notices being checked and sent in the background.
func (t *Tracker) waitNotices() { t.pending.Wait() }

// unreserve gives back a notice the shared claim refused; capped: the
// servers' common cap held it back, so it counts as skipped. If the hour
// rolled over meanwhile, this lowers the new hour's count; the guard keeps it
// from going below zero and the shared cap still holds.
func (t *Tracker) unreserve(capped bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.notices > 0 {
		t.notices--
	}
	if capped {
		t.skipped++
	}
}

// Flush waits for queued events (at shutdown).
func (t *Tracker) Flush(timeout time.Duration) {
	if t == nil {
		return
	}
	// Notices still being checked go out first (bounded by timeout).
	done := make(chan struct{})
	go func() { t.waitNotices(); close(done) }()
	select {
	case <-done:
	case <-time.After(timeout):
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

// telegramRetryDelays: the pauses before the second and third try of a
// notice (a var for tests).
var telegramRetryDelays = []time.Duration{5 * time.Second, 30 * time.Second}

// telegramSecond is Telegram's second (retry_after counts them; a var for
// tests); telegramMaxRetryAfter is the longest wait sat out before a retry;
// telegramTimeout bounds one request.
var (
	telegramSecond        = time.Second
	telegramMaxRetryAfter = 120
	telegramTimeout       = 10 * time.Second
)

// TelegramThread is Telegram for a topic of a forum group: the notice goes to
// threadID (empty: the group itself), and onFail runs once if it was not
// delivered (request error or a non-200 answer), so the caller can use
// another channel at once. Nil when the bot or the chat is not set.
func TelegramThread(token, chatID, threadID, base string, log *slog.Logger) func(text string, onFail func()) {
	return telegramSender(token, chatID, threadID, base, log, nil)
}

// TelegramRetrying is Telegram for notices with no other channel (the
// admins' chat): a network error, 429 or 5xx is tried twice more
// (telegramRetryDelays) before onFail runs. Nil when not set.
func TelegramRetrying(token, chatID, base string, log *slog.Logger) func(text string, onFail func()) {
	return telegramSender(token, chatID, "", base, log, telegramRetryDelays)
}

// TelegramDelivery sends one notice within the caller's context. A durable
// worker owns retries and can fall back to email after this attempt fails.
func TelegramDelivery(token, chatID, threadID, base string, log *slog.Logger) func(context.Context, string) error {
	if token == "" || chatID == "" {
		return nil
	}
	if base == "" {
		base = "https://api.telegram.org"
	}
	client := &http.Client{Timeout: telegramTimeout}
	endpoint := base + "/bot" + token + "/sendMessage"
	return func(ctx context.Context, text string) error {
		form := url.Values{"chat_id": {chatID}, "text": {text}}
		if threadID != "" {
			form.Set("message_thread_id", threadID)
		}
		resp, err := telegramPost(ctx, client, endpoint, form)
		if err != nil {
			return errors.New("telegram request failed") // transport errors can include the bot token
		}
		defer func() { _ = resp.Body.Close() }() // Delivery is determined by the HTTP status.
		if resp.StatusCode != http.StatusOK {
			if log != nil {
				log.Warn("telegram notice not sent", "status", resp.StatusCode)
			}
			return errors.New("telegram rejected notice")
		}
		return nil
	}
}

func telegramPost(ctx context.Context, client *http.Client, endpoint string, form url.Values) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return client.Do(req)
}

func telegramSender(token, chatID, threadID, base string, log *slog.Logger, retries []time.Duration) func(text string, onFail func()) {
	if token == "" || chatID == "" {
		return nil
	}
	if base == "" {
		base = "https://api.telegram.org"
	}
	client := &http.Client{Timeout: telegramTimeout}
	endpoint := base + "/bot" + token + "/sendMessage"
	return func(text string, onFail func()) {
		go func() {
			form := url.Values{"chat_id": {chatID}, "text": {text}}
			if threadID != "" {
				form.Set("message_thread_id", threadID)
			}
			for try := 0; ; try++ {
				retry := false
				var wait time.Duration
				resp, err := telegramPost(context.Background(), client, endpoint, form)
				if err == nil {
					after := retryAfter(resp)
					_ = resp.Body.Close()
					if resp.StatusCode == http.StatusOK {
						return
					}
					retry = resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
					// Telegram names the wait for a 429: sit it out if it is
					// short, else give up now (the next daily check reminds).
					if after > telegramMaxRetryAfter {
						retry = false
					}
					wait = time.Duration(after) * telegramSecond
					if log != nil {
						log.Warn("telegram notice not sent", "status", resp.StatusCode, "try", try+1)
					}
				} else {
					// A timeout may come after Telegram delivered: a retry could
					// post the notice twice.
					var ne net.Error
					retry = !errors.As(err, &ne) || !ne.Timeout()
					if log != nil {
						log.Warn("telegram notice not sent: request failed", "try", try+1, "timeout", !retry)
					}
				}
				if !retry || try >= len(retries) {
					break
				}
				time.Sleep(max(retries[try], wait))
			}
			if onFail != nil {
				onFail()
			}
		}()
	}
}

// retryAfter is parameters.retry_after of a Telegram error answer (seconds),
// 0 when absent.
func retryAfter(resp *http.Response) int {
	var body struct {
		Parameters struct {
			RetryAfter int `json:"retry_after"`
		} `json:"parameters"`
	}
	if resp.StatusCode != http.StatusTooManyRequests || json.NewDecoder(io.LimitReader(resp.Body, 4096)).Decode(&body) != nil {
		return 0
	}
	return body.Parameters.RetryAfter
}
