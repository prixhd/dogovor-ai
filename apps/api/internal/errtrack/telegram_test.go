package errtrack

import (
	"bytes"
	"io"
	"log/slog"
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
