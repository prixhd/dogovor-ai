package server

import (
	"net/http/httptest"
	"testing"
	"time"
)

// Owner, 08.12: one address may make only so many API requests a minute,
// before any handler (and any database query) runs.
func TestIPLimitStopsOneAddress(t *testing.T) {
	ts, _ := newTestServer(t, func(s *Server) { s.Cfg.APIPerMinuteIP = 3 })
	c, other := newClient(t, ts), newClient(t, ts)
	for i := 0; i < 3; i++ {
		if r := c.do("GET", "/templates", nil); r.Code != 200 {
			t.Fatalf("%d: %d", i, r.Code)
		}
	}
	r := c.do("GET", "/templates", nil)
	if r.Code != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("4th request: %d %v", r.Code, r.Header)
	}
	if r := other.do("GET", "/templates", nil); r.Code != 200 {
		t.Fatalf("another address: %d", r.Code)
	}
	if r := c.do("GET", "/healthz", nil); r.Code != 200 {
		t.Fatalf("health checks are not limited: %d", r.Code)
	}
}

// The web server's own requests (page rendering) reach the API directly,
// without the proxy's X-Forwarded-For: they are not one visitor and stay
// unlimited. In production the API is reachable only through Caddy and the
// web container.
func TestIPLimitSkipsRequestsNotFromTheProxy(t *testing.T) {
	_, s := newTestServer(t, func(s *Server) { s.Cfg.APIPerMinuteIP = 1 })
	h := s.Router()
	for i := 0; i < 3; i++ {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/templates", nil))
		if w.Code != 200 {
			t.Fatalf("%d: %d", i, w.Code)
		}
	}
}

func TestIPWindowResets(t *testing.T) {
	l := newIPWindow(2, time.Minute)
	now := time.Unix(1_000_000_020, 0)
	for i, want := range []bool{true, true, false} {
		if got := l.allow("a", now); got != want {
			t.Fatalf("request %d in one window: %v, want %v", i+1, got, want)
		}
	}
	if !l.allow("a", now.Add(time.Minute)) {
		t.Fatal("next window starts fresh")
	}
	if len(l.counts) != 1 {
		t.Fatalf("old window kept: %d keys", len(l.counts))
	}
}
