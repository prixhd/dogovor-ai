package errtrack

import (
	"strings"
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
	a.waitNotices()
	b.noticeOnce("db", "база")
	b.waitNotices()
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
		trackers[i%2].waitNotices()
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
	tk.waitNotices()
	asked := calls
	tk.noticeOnce("db", "база")
	tk.waitNotices()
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
		if key == "notice:"+kindKey("slow") {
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
	tk.waitNotices()
}

// The shared check is a database query: a failing request must not wait for
// it (a slow database is exactly when errors come in).
func TestSlowClaimDoesNotHoldTheRequest(t *testing.T) {
	n := &notes{}
	release := make(chan struct{})
	tk := newClaimTracker(t, n, func(string, int, time.Duration) bool { <-release; return true })
	returned := make(chan struct{})
	go func() { tk.noticeOnce("db", "база"); close(returned) }()
	select {
	case <-returned:
	case <-time.After(500 * time.Millisecond):
		close(release)
		t.Fatal("noticeOnce waited for the shared check")
	}
	close(release)
	tk.waitNotices()
	if got := len(n.all()); got != 1 {
		t.Fatalf("notices after the check: %d, want 1", got)
	}
}

// Kinds of site errors carry a path sent by the browser; the key kept in the
// database names the kind by a hash, not by its text.
func TestClaimKeyHidesTheKind(t *testing.T) {
	n := &notes{}
	var keys []string
	var mu sync.Mutex
	tk := newClaimTracker(t, n, func(key string, _ int, _ time.Duration) bool {
		mu.Lock()
		keys = append(keys, key)
		mu.Unlock()
		return true
	})
	tk.noticeOnce("site browser /check/Иванов-паспорт-4510", "сайт")
	tk.waitNotices()
	mu.Lock()
	defer mu.Unlock()
	if len(keys) == 0 {
		t.Fatal("claim not asked")
	}
	for _, k := range keys {
		if strings.Contains(k, "Иванов") || strings.Contains(k, "check") || len(k) > 64 {
			t.Errorf("key %q shows the kind", k)
		}
	}
}
