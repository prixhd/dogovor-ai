package server

import (
	"context"
	"errors"
	"go/ast"
	"go/types"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/tools/go/packages"

	"github.com/dogovor-ai/api/internal/store"
)

// denyAll refuses every hit once on; it counts the hits it saw.
type denyAll struct {
	on   atomic.Bool
	hits atomic.Int64
}

func (d *denyAll) Count(context.Context, string, time.Duration) (int, error) { return 0, nil }

func (d *denyAll) Hit(context.Context, string, int, time.Duration) (bool, error) {
	d.hits.Add(1)
	return !d.on.Load(), nil
}

// recordLimiter remembers each limit asked for and refuses keys that start
// with deny; everything else passes.
type recordLimiter struct {
	deny string
	mu   sync.Mutex
	asks []limitAsk
}

type limitAsk struct {
	key    string
	limit  int
	window time.Duration
}

func (l *recordLimiter) Count(context.Context, string, time.Duration) (int, error) { return 0, nil }

func (l *recordLimiter) Hit(_ context.Context, key string, limit int, window time.Duration) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.asks = append(l.asks, limitAsk{key, limit, window})
	return l.deny == "" || !strings.HasPrefix(key, l.deny), nil
}

// seen returns the last ask whose key starts with prefix.
func (l *recordLimiter) seen(prefix string) (limitAsk, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i := len(l.asks) - 1; i >= 0; i-- {
		if strings.HasPrefix(l.asks[i].key, prefix) {
			return l.asks[i], true
		}
	}
	return limitAsk{}, false
}

// Every rate-limited path asks the server's Limiter, so a replacement
// (Redis later) takes over all of them.
func TestDeniedLimiterAnswers429(t *testing.T) {
	d := &denyAll{}
	ts, s := newTestServer(t, func(s *Server) { s.Limits = d })
	c := newClient(t, ts)
	email := c.register()
	// 2FA attempts: a staff member mid-enrolment, set up before the limiter
	// starts refusing.
	staff := newClient(t, ts)
	asRoleNoMFA(t, s, staff, store.RoleAdmin)
	if r := staff.do("POST", "/auth/mfa/setup", map[string]string{"token": staff.mfaToken()}); r.Code != 200 {
		t.Fatalf("mfa setup: %d %s", r.Code, r.Body)
	}
	d.on.Store(true)

	cases := []struct {
		name string
		code string // a 429 from the daily AI quota must not pass for this one
		call func() resp
	}{
		{"login", "rate_limited", func() resp {
			return newClient(t, ts).do("POST", "/auth/login", map[string]string{"email": email, "password": testPassword})
		}},
		{"register", "rate_limited", func() resp {
			return newClient(t, ts).do("POST", "/auth/register", map[string]any{"email": uniqueEmail(), "password": testPassword, "name": "Тест", "consent": true})
		}},
		{"calc", "calc_rate", func() resp {
			return c.do("POST", "/calc/395", map[string]any{"amount": "100000", "from": "2024-01-01", "to": "2024-12-31"})
		}},
		// AI before the check: a check spends the daily AI quota.
		{"ai", "ai_burst", func() resp { return chat(c, "какой срок исковой давности?", nil) }},
		{"check", "check_rate", func() resp { return c.upload("Договор поставки.docx", contractDOCX(t)) }},
		// Guessing picture names costs a request to the paid bucket each.
		{"uploads", "rate_limited", func() resp { return newClient(t, ts).do("GET", "/uploads/0123456789abcdef0123456789abcdef.png", nil) }},
		{"mfa", "rate_limited", func() resp {
			return staff.do("POST", "/auth/mfa/enable", map[string]string{"code": "000000", "token": staff.mfaToken()})
		}},
	}
	for _, tc := range cases {
		before := d.hits.Load()
		r := tc.call()
		if r.Code != 429 || !strings.Contains(r.Body, `"error":"`+tc.code+`"`) {
			t.Errorf("%s: %d %s, want 429 %s", tc.name, r.Code, r.Body, tc.code)
		}
		if d.hits.Load() == before {
			t.Errorf("%s: the Limiter was not asked", tc.name)
		}
	}
}

// No handler goes around the Limiter to the database.
func TestNoDirectStoreHit(t *testing.T) {
	if hits := directStoreHits(t, "."); len(hits) > 0 {
		t.Errorf("Store.Hit used directly (use s.limiter().Hit): %v", hits)
	}
	// The check sees a call through another variable, a method value and a call through an embedded field.
	if hits := directStoreHits(t, "./testdata/hitbypass"); len(hits) != 3 {
		t.Errorf("bypass not caught: %v", hits)
	}
}

// directStoreHits lists the places in the package's non-test files that
// use (*store.Store).Hit, found by type, not by text.
func directStoreHits(t *testing.T, dir string) []string {
	t.Helper()
	cfg := &packages.Config{Mode: packages.NeedName | packages.NeedFiles | packages.NeedSyntax | packages.NeedTypes | packages.NeedTypesInfo, Dir: dir}
	pkgs, err := packages.Load(cfg, ".")
	if err != nil || len(pkgs) != 1 || len(pkgs[0].Errors) > 0 {
		t.Fatalf("load %s: %v %v", dir, err, pkgs)
	}
	p := pkgs[0]
	var hits []string
	for _, f := range p.Syntax {
		ast.Inspect(f, func(n ast.Node) bool {
			se, ok := n.(*ast.SelectorExpr)
			if !ok || se.Sel.Name != "Hit" {
				return true
			}
			// The method itself, not the receiver's type: a call through an
			// embedded field or a method expression is still (*store.Store).Hit.
			sel := p.TypesInfo.Selections[se]
			if sel == nil {
				return true
			}
			if fn, ok := sel.Obj().(*types.Func); ok && fn.FullName() == "(*github.com/dogovor-ai/api/internal/store.Store).Hit" {
				hits = append(hits, p.Fset.Position(se.Pos()).String())
			}
			return true
		})
	}
	return hits
}

// A server built without Limits (tests, tools) limits through Postgres.
func TestLimiterDefaultsToStore(t *testing.T) {
	st := &store.Store{}
	if got := (&Server{Store: st}).limiter(); got != Limiter(st) {
		t.Fatalf("limiter() = %v, want the store", got)
	}
}

// Two servers in one group share the right to post a notice; another group
// (another test server, or another site on the same database) does not.
func TestClaimNoticeSharedBetweenInstances(t *testing.T) {
	_, first := newTestServer(t)
	second := &Server{Cfg: first.Cfg, DB: first.DB, Store: first.Store, Log: first.Log}
	second.useMailQueue(first.mailQueue)
	if !first.claimNotice("notice:x", 1, time.Hour) {
		t.Fatal("first server: refused")
	}
	if second.claimNotice("notice:x", 1, time.Hour) {
		t.Fatal("second server of the same group: allowed")
	}
	_, other := newTestServer(t)
	if !other.claimNotice("notice:x", 1, time.Hour) {
		t.Fatal("server of another group: refused")
	}
}

type failingLimiter struct{}

func (failingLimiter) Count(context.Context, string, time.Duration) (int, error) {
	return 0, errors.New("database is down")
}

func (failingLimiter) Hit(context.Context, string, int, time.Duration) (bool, error) {
	return false, errors.New("database is down")
}

type hangingLimiter struct{}

func (hangingLimiter) Count(ctx context.Context, _ string, _ time.Duration) (int, error) {
	<-ctx.Done()
	return 0, ctx.Err()
}

func (hangingLimiter) Hit(ctx context.Context, _ string, _ int, _ time.Duration) (bool, error) {
	<-ctx.Done()
	return false, ctx.Err()
}

// A broken or hung database must not silence error notices: they are how
// the owner learns that something is wrong.
func TestClaimNoticeFailsOpen(t *testing.T) {
	old := claimTimeout
	claimTimeout = 100 * time.Millisecond
	t.Cleanup(func() { claimTimeout = old })
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	if !(&Server{Limits: failingLimiter{}, Log: log}).claimNotice("notice:x", 1, time.Hour) {
		t.Fatal("database error: notice refused")
	}
	start := time.Now()
	if !(&Server{Limits: hangingLimiter{}, Log: log}).claimNotice("notice:x", 1, time.Hour) {
		t.Fatal("hung database: notice refused")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("hung database: waited %v", d)
	}
}
