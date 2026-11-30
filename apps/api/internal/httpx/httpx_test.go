package httpx

import (
	"net/http/httptest"
	"testing"
)

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "10.0.0.1:1234"
	// Client-sent value, then what Caddy saw, then what Next.js saw (Caddy).
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7, 172.18.0.5")
	for hops, want := range map[int]string{0: "10.0.0.1", 1: "172.18.0.5", 2: "203.0.113.7"} {
		if got := ClientIP(r, hops); got != want {
			t.Errorf("hops %d: %s, want %s", hops, got, want)
		}
	}
	// Fewer entries than hops: the leftmost known address, never a spoofable extra.
	r.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := ClientIP(r, 2); got != "203.0.113.9" {
		t.Errorf("short chain: %s", got)
	}
	// Garbage falls back to the connection address.
	r.Header.Set("X-Forwarded-For", "not-an-ip")
	if got := ClientIP(r, 1); got != "10.0.0.1" {
		t.Errorf("garbage: %s", got)
	}
}
