package errtrack

import (
	"bytes"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// syncBuf is a log sink safe to read while the background sender writes.
type syncBuf struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuf) Write(p []byte) (int, error) { s.mu.Lock(); defer s.mu.Unlock(); return s.b.Write(p) }
func (s *syncBuf) String() string              { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

func TestTelegramPostsToChatWithoutLoggingToken(t *testing.T) {
	got := make(chan url.Values, 1)
	var path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		v, _ := url.ParseQuery(string(body))
		got <- v
		w.WriteHeader(http.StatusBadGateway) // a failure must be logged without the token
	}))
	defer srv.Close()
	var logs syncBuf
	send := Telegram("123:SECRET-BOT-TOKEN", "-100500", srv.URL, slog.New(slog.NewTextHandler(&logs, nil)))
	send("🐞 Ошибка на сайте")
	select {
	case v := <-got:
		if v.Get("chat_id") != "-100500" || v.Get("text") != "🐞 Ошибка на сайте" {
			t.Fatalf("form = %v", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no request to Telegram")
	}
	if path != "/bot123:SECRET-BOT-TOKEN/sendMessage" {
		t.Fatalf("path = %q", path)
	}
	for i := 0; i < 50 && logs.String() == ""; i++ { // the failure is logged after the answer
		time.Sleep(20 * time.Millisecond)
	}
	if strings.Contains(logs.String(), "SECRET-BOT-TOKEN") {
		t.Fatalf("token in logs: %s", logs.String())
	}
	if !strings.Contains(logs.String(), "telegram") {
		t.Fatalf("failure not logged: %q", logs.String())
	}
}

func TestTelegramDisabledWithoutSettings(t *testing.T) {
	if Telegram("", "-1", "", nil) != nil || Telegram("x", "", "", nil) != nil {
		t.Fatal("want nil notifier when the bot or chat is not set")
	}
}

func TestTelegramThreadSendsThreadAndReportsFailure(t *testing.T) {
	got := make(chan url.Values, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		v, _ := url.ParseQuery(string(body))
		got <- v
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()
	failed := make(chan struct{}, 2)
	send := TelegramThread("1:T", "-100", "7", srv.URL, nil)
	send("Новое обращение", func() { failed <- struct{}{} })
	select {
	case v := <-got:
		if v.Get("chat_id") != "-100" || v.Get("message_thread_id") != "7" || v.Get("text") != "Новое обращение" {
			t.Fatalf("form = %v", v)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no request to Telegram")
	}
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("onFail not called")
	}
	select {
	case <-failed:
		t.Fatal("onFail called twice")
	case <-time.After(100 * time.Millisecond):
	}
	if TelegramThread("", "-1", "", "", nil) != nil || TelegramThread("x", "", "7", "", nil) != nil {
		t.Fatal("want nil notifier when the bot or chat is not set")
	}
}

// Telegram out of reach (connection refused): the help request's notice is
// not retried, and onFail (the staff email) runs once.
func TestTelegramThreadNetworkError(t *testing.T) {
	// A listener that drops every connection: the request fails with a
	// network error (not a timeout), and the accepts count the attempts.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ln.Close() }()
	var accepts atomic.Int32
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			accepts.Add(1)
			_ = c.Close()
		}
	}()
	failed := make(chan struct{}, 2)
	TelegramThread("1:T", "-100", "7", "http://"+ln.Addr().String(), nil)("x", func() { failed <- struct{}{} })
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("onFail not called")
	}
	select {
	case <-failed:
		t.Fatal("onFail called twice")
	case <-time.After(100 * time.Millisecond):
	}
	if n := accepts.Load(); n != 1 {
		t.Fatalf("attempts %d, want 1", n)
	}
}

// quickRetries makes the pauses between Telegram attempts short for a test.
func quickRetries(t *testing.T) {
	t.Helper()
	old := telegramRetryDelays
	telegramRetryDelays = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { telegramRetryDelays = old })
}

// A notice with a fallback (a help request has the staff email) is tried
// once: the email must not wait for the retries.
func TestTelegramThreadDoesNotRetry(t *testing.T) {
	quickRetries(t)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()
	failed := make(chan struct{}, 1)
	TelegramThread("1:T", "-100", "", srv.URL, nil)("x", func() { failed <- struct{}{} })
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("onFail not called")
	}
	time.Sleep(50 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
}

// A notice with no fallback (the admins' chat) is tried twice more on a network error, 429 or 5xx;
// onFail runs only after the last try, and a success stops the tries.
func TestTelegramThreadRetries(t *testing.T) {
	quickRetries(t)
	var calls atomic.Int32
	codes := []int{http.StatusBadGateway, http.StatusTooManyRequests, http.StatusOK}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := calls.Add(1)
		w.WriteHeader(codes[min(int(n), len(codes))-1])
	}))
	defer srv.Close()
	failed := make(chan struct{}, 1)
	TelegramRetrying("1:T", "-100", srv.URL, nil)("x", func() { failed <- struct{}{} })
	time.Sleep(300 * time.Millisecond)
	if calls.Load() != 3 || len(failed) != 0 {
		t.Fatalf("calls %d failed %d", calls.Load(), len(failed))
	}

	// 400 is our mistake: trying again will not help.
	calls.Store(0)
	codes = []int{http.StatusBadRequest, http.StatusOK}
	TelegramRetrying("1:T", "-100", srv.URL, nil)("x", func() { failed <- struct{}{} })
	select {
	case <-failed:
	case <-time.After(5 * time.Second):
		t.Fatal("onFail not called")
	}
	if calls.Load() != 1 {
		t.Fatalf("400 retried: %d", calls.Load())
	}
}

// telegramScale makes Telegram's seconds milliseconds and the client
// timeout short for a test.
func telegramScale(t *testing.T, timeout time.Duration) {
	t.Helper()
	quickRetries(t)
	oldUnit, oldTimeout := telegramSecond, telegramTimeout
	telegramSecond, telegramTimeout = time.Millisecond, timeout
	t.Cleanup(func() { telegramSecond, telegramTimeout = oldUnit, oldTimeout })
}

// A 429 names how long to wait (parameters.retry_after): the next try
// waits that long, not the shorter default pause.
func TestTelegramWaitsRetryAfter(t *testing.T) {
	telegramScale(t, 5*time.Second)
	var mu sync.Mutex
	var at []time.Time
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		at = append(at, time.Now())
		n := len(at)
		mu.Unlock()
		if n == 1 {
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = io.WriteString(w, `{"ok":false,"error_code":429,"description":"Too Many Requests: retry after 100","parameters":{"retry_after":100}}`)
			return
		}
		_, _ = io.WriteString(w, `{"ok":true}`)
	}))
	defer srv.Close()
	failed := make(chan struct{}, 1)
	TelegramRetrying("1:T", "-100", srv.URL, nil)("x", func() { failed <- struct{}{} })
	time.Sleep(600 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(at) != 2 || len(failed) != 0 {
		t.Fatalf("calls %d failed %d", len(at), len(failed))
	}
	if gap := at[1].Sub(at[0]); gap < 90*time.Millisecond {
		t.Fatalf("waited %v, Telegram asked for 100", gap)
	}
}

// A wait longer than telegramMaxRetryAfter is not sat out: the notice
// fails at once (the next daily check reminds).
func TestTelegramGivesUpOnALongRetryAfter(t *testing.T) {
	telegramScale(t, 5*time.Second)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = io.WriteString(w, `{"ok":false,"error_code":429,"parameters":{"retry_after":100000}}`)
	}))
	defer srv.Close()
	failed := make(chan struct{}, 1)
	TelegramRetrying("1:T", "-100", srv.URL, nil)("x", func() { failed <- struct{}{} })
	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("onFail not called")
	}
	if calls.Load() != 1 {
		t.Fatalf("calls %d", calls.Load())
	}
}

// A timeout may come after Telegram has delivered: trying again could post
// the notice twice, so a timeout is not retried.
func TestTelegramDoesNotRetryATimeout(t *testing.T) {
	telegramScale(t, 50*time.Millisecond)
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(200 * time.Millisecond)
	}))
	defer srv.Close()
	failed := make(chan struct{}, 1)
	TelegramRetrying("1:T", "-100", srv.URL, nil)("x", func() { failed <- struct{}{} })
	select {
	case <-failed:
	case <-time.After(3 * time.Second):
		t.Fatal("onFail not called")
	}
	time.Sleep(100 * time.Millisecond)
	if calls.Load() != 1 {
		t.Fatalf("timeout retried: %d calls", calls.Load())
	}
}

func TestTelegramDeliveryReportsServerFailureToWorker(t *testing.T) {
	status := atomic.Int32{}
	status.Store(http.StatusBadGateway)
	endpoint := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.FormValue("chat_id") != "-100" ||
			r.FormValue("message_thread_id") != "42" || r.FormValue("text") != "Тестовое уведомление" {
			t.Error("unexpected Telegram request")
		}
		w.WriteHeader(int(status.Load()))
	}))
	defer endpoint.Close()
	send := TelegramDelivery("test-token", "-100", "42", endpoint.URL, nil)
	if err := send(t.Context(), "Тестовое уведомление"); err == nil {
		t.Fatal("worker did not receive a delivery failure")
	}
	status.Store(http.StatusOK)
	if err := send(t.Context(), "Тестовое уведомление"); err != nil {
		t.Fatal(err)
	}
}
