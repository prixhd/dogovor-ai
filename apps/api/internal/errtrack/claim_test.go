package errtrack

import (
	"sync"
	"testing"
	"time"
)

// sharedClaim stands in for rate_buckets within one window: counts per key,
// shared by every tracker (server) that uses it.
type sharedClaim struct {
	mu    sync.Mutex
	n     map[string]int
	calls int
}

func (c *sharedClaim) claim(key string, limit int, _ time.Duration) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	c.calls++
	if c.n[key] >= limit {
		return false
	}
	c.n[key]++
	return true
}

func newClaimTracker(t *testing.T, n *notes, claim func(string, int, time.Duration) bool) *Tracker {
	t.Helper()
	tk, err := New(Options{DSN: "https://key@errors.example.test/1", Transport: &memTransport{}, Notify: n.add, Claim: claim})
	if err != nil {
		t.Fatal(err)
	}
	return tk
}

// Two servers, one error: one notice in the group, not one per server.
func TestNoticeOnceAcrossTrackers(t *testing.T) {
	n, c := &notes{}, &sharedClaim{}
	a, b := newClaimTracker(t, n, c.claim), newClaimTracker(t, n, c.claim)
	a.noticeOnce("db", "база")
	b.noticeOnce("db", "база")
	if got := len(n.all()); got != 1 {
		t.Fatalf("notices: %d, want 1", got)
	}
}

// The cap of notices an hour holds for all servers together.
func TestNoticeCapAcrossTrackers(t *testing.T) {
	n, c := &notes{}, &sharedClaim{}
	trackers := []*Tracker{newClaimTracker(t, n, c.claim), newClaimTracker(t, n, c.claim)}
	for i, kind := range []string{"k1", "k2", "k3", "k4", "k5", "k6"} {
		trackers[i%2].noticeOnce(kind, kind)
	}
	if got := len(n.all()); got != maxNoticesPerHour {
		t.Fatalf("notices: %d, want %d", got, maxNoticesPerHour)
	}
}

// Refused by the shared check: no notice, and this server does not ask
// again about the same kind within the hour.
func TestClaimDeniedSilences(t *testing.T) {
	n := &notes{}
	calls := 0
	tk := newClaimTracker(t, n, func(string, int, time.Duration) bool { calls++; return false })
	tk.noticeOnce("db", "база")
	asked := calls
	tk.noticeOnce("db", "база")
	if len(n.all()) != 0 {
		t.Fatalf("notices: %v", n.all())
	}
	if asked == 0 || calls != asked {
		t.Fatalf("claim calls: first %d, after repeat %d", asked, calls)
	}
}

// Without a shared check a tracker works alone, as before.
func TestNoClaimUnchanged(t *testing.T) {
	n := &notes{}
	tk := newClaimTracker(t, n, nil)
	tk.noticeOnce("db", "база")
	tk.noticeOnce("db", "база")
	if got := len(n.all()); got != 1 {
		t.Fatalf("notices: %d, want 1", got)
	}
}

// A slow shared check (a query to the database) must not hold the other
// errors of the process.
func TestSlowClaimDoesNotHoldOthers(t *testing.T) {
	n := &notes{}
	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	tk := newClaimTracker(t, n, func(key string, _ int, _ time.Duration) bool {
		if key == "notice:slow" {
			entered <- struct{}{}
			<-release
		}
		return true
	})
	go tk.noticeOnce("slow", "медленно")
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		close(release)
		t.Fatal("the shared check was not asked")
	}
	done := make(chan struct{})
	go func() { tk.noticeOnce("fast", "быстро"); close(done) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("a notice waited for another kind's shared check")
	}
	close(release)
}
