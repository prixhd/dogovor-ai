package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/store"
)

// denyAll refuses every hit once on; it counts the hits it saw.
type denyAll struct {
	on   atomic.Bool
	hits atomic.Int64
}

func (d *denyAll) Hit(context.Context, string, int, time.Duration) (bool, error) {
	d.hits.Add(1)
	return !d.on.Load(), nil
}

// Every rate-limited path asks the server's Limiter, so a replacement
// (Redis later) takes over all of them.
func TestDeniedLimiterAnswers429(t *testing.T) {
	d := &denyAll{}
	ts, _ := newTestServer(t, func(s *Server) { s.Limits = d })
	c := newClient(t, ts)
	email := c.register()
	d.on.Store(true)

	cases := []struct {
		name string
		call func() resp
	}{
		{"login", func() resp {
			return newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword})
		}},
		{"register", func() resp {
			return newClient(t, ts).do("POST", "/auth/register", map[string]any{"email": uniqueEmail(), "password": testPassword, "name": "Тест", "consent": true})
		}},
		{"calc", func() resp {
			return c.do("POST", "/calc/395", map[string]any{"amount": "100000", "from": "2024-01-01", "to": "2024-12-31"})
		}},
		// AI before the check: a check spends the daily AI quota.
		{"ai", func() resp { return chat(c, "какой срок исковой давности?", nil) }},
		{"check", func() resp { return c.upload("Договор поставки.docx", contractDOCX(t)) }},
	}
	for _, tc := range cases {
		before := d.hits.Load()
		r := tc.call()
		if r.Code != 429 {
			t.Errorf("%s: %d %s, want 429", tc.name, r.Code, r.Body)
		}
		if d.hits.Load() == before {
			t.Errorf("%s: the Limiter was not asked", tc.name)
		}
	}
}

// No handler goes around the Limiter to the database.
func TestNoDirectStoreHit(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(b), "Store.Hit(") {
			t.Errorf("%s calls Store.Hit directly; use s.limiter().Hit", f)
		}
	}
}

// A server built without Limits (tests, tools) limits through Postgres.
func TestLimiterDefaultsToStore(t *testing.T) {
	st := &store.Store{}
	if got := (&Server{Store: st}).limiter(); got != Limiter(st) {
		t.Fatalf("limiter() = %v, want the store", got)
	}
}
