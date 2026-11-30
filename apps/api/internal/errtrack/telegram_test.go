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
