package store

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/testutil"
)

// newStore is a store on the test database with the test data cipher.
func newStore(t *testing.T) *Store { return New(testutil.DB(t)).WithCipher(testutil.DataBox(t)) }

func uniqueEmail() string { return uuid.NewString()[:8] + "@test.ru" }

func TestUsersAndSessions(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := uniqueEmail()
	u, err := s.CreateUser(ctx, "  "+email+" ", "Анна", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateUser(ctx, email, "Дубль", "hash"); !errors.Is(err, ErrEmailTaken) {
		t.Fatalf("duplicate email: %v", err)
	}
	tok, csrf, err := s.CreateSession(ctx, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	sess, err := s.SessionByToken(ctx, tok)
	if err != nil || sess.User.ID != u.ID || sess.CSRF != csrf {
		t.Fatalf("session: %v %+v", err, sess)
	}
	_ = s.DeleteSession(ctx, tok)
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatal("session should be gone")
	}
}

// TestDocumentOwnership: a user must never read, change or delete another
// user's document (IDOR).
func TestDocumentOwnership(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	alice, _ := s.CreateUser(ctx, uniqueEmail(), "A", "h")
	bob, _ := s.CreateUser(ctx, uniqueEmail(), "B", "h")
	doc, err := s.CreateDocument(ctx, alice.ID, "trudovoy-dogovor", 1, "Договор", json.RawMessage(`{"a":1}`), json.RawMessage(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetDocument(ctx, bob.ID, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob read alice's document")
	}
	title := "взлом"
	if _, err := s.UpdateDocument(ctx, bob.ID, doc.ID, &title, nil, nil); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob updated alice's document")
	}
	if _, err := s.DuplicateDocument(ctx, bob.ID, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob duplicated alice's document")
	}
	if err := s.DeleteDocument(ctx, bob.ID, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob deleted alice's document")
	}
	list, _ := s.ListDocuments(ctx, bob.ID)
	if len(list) != 0 {
		t.Fatal("bob sees alice's documents")
	}
	newTitle := "Договор 2"
	upd, err := s.UpdateDocument(ctx, alice.ID, doc.ID, &newTitle, nil, json.RawMessage(`{"deleted":["x"]}`))
	if err != nil || upd.Title != newTitle || string(upd.Data) != `{"a":1}` {
		t.Fatalf("alice update: %v %s %s", err, upd.Title, upd.Data)
	}
	dup, err := s.DuplicateDocument(ctx, alice.ID, doc.ID)
	if err != nil || dup.Title != "Договор 2 (копия)" {
		t.Fatalf("duplicate: %v %s", err, dup.Title)
	}
}

func TestPartyOwnership(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	alice, _ := s.CreateUser(ctx, uniqueEmail(), "A", "h")
	bob, _ := s.CreateUser(ctx, uniqueEmail(), "B", "h")
	p, err := s.CreateParty(ctx, alice.ID, "org", "Ромашка", map[string]string{"inn": "7707083893"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetParty(ctx, bob.ID, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob read alice's card")
	}
	if _, err := s.UpdateParty(ctx, bob.ID, p.ID, "org", "x", nil); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob updated alice's card")
	}
	if err := s.DeleteParty(ctx, bob.ID, p.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("bob deleted alice's card")
	}
}

func TestTakeDailyAndHit(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	subj := "test:" + uuid.NewString()
	for i := 1; i <= 3; i++ {
		n, ok, err := s.TakeDaily(ctx, subj, "ai", 3)
		if err != nil || !ok || n != i {
			t.Fatalf("take %d: %v %v %d", i, err, ok, n)
		}
	}
	if _, ok, _ := s.TakeDaily(ctx, subj, "ai", 3); ok {
		t.Fatal("limit not enforced")
	}
	_ = s.RefundDaily(ctx, subj, "ai")
	if n, _ := s.UsedDaily(ctx, subj, "ai"); n != 2 {
		t.Fatalf("refund: %d", n)
	}
	key := "login:" + uuid.NewString()
	for i := 0; i < 5; i++ {
		ok, err := s.Hit(ctx, key, 5, time.Hour)
		if err != nil || !ok {
			t.Fatal("hit within limit rejected")
		}
	}
	if ok, _ := s.Hit(ctx, key, 5, time.Hour); ok {
		t.Fatal("rate limit not enforced")
	}
}

func TestTakeDailyN(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	subj := "test:" + uniqueEmail()
	if n, ok, err := s.TakeDailyN(ctx, subj, "ai", 5, 5); err != nil || !ok || n != 5 {
		t.Fatalf("take 5 of 5: %d %v %v", n, ok, err)
	}
	if _, ok, _ := s.TakeDailyN(ctx, subj, "ai", 5, 1); ok {
		t.Fatal("over the limit must fail")
	}
	_ = s.RefundDailyN(ctx, subj, "ai", 5)
	if n, ok, err := s.TakeDaily(ctx, subj, "ai", 5); err != nil || !ok || n != 1 {
		t.Fatalf("after refund: %d %v %v", n, ok, err)
	}
	if _, ok, _ := s.TakeDailyN(ctx, "test:"+uniqueEmail(), "ai", 3, 5); ok {
		t.Fatal("cost above the limit must fail on a fresh counter")
	}
}

func TestSeedKeyRatesOnce(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	// The shared test DB is seeded once for all packages; the flag must make
	// any later seed a no-op, even after the table is emptied by an admin.
	// The first seed uses the real rates, as the server does: on a fresh DB
	// this test may run before the server tests, which need the full table.
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "knowledge", "key-rates.json"))
	if err != nil {
		t.Fatal(err)
	}
	rates, err := calc.ParseRates(b)
	if err != nil {
		t.Fatal(err)
	}
	real := make(map[time.Time]int, len(rates))
	for _, r := range rates {
		real[r.From] = r.BP
	}
	_, _ = s.SeedKeyRates(ctx, real)
	n, err := s.SeedKeyRates(ctx, map[time.Time]int{time.Date(2099, 1, 1, 0, 0, 0, 0, time.UTC): 100})
	if err != nil || n != 0 {
		t.Fatalf("second seed must insert nothing: %d %v", n, err)
	}
	list, _ := s.ListKeyRates(ctx)
	for _, k := range list {
		if k.From.Year() == 2099 {
			t.Fatal("second seed inserted a rate")
		}
	}
}

// Regression (checkpoint F1): cleanup triggered by a short window must not
// erase the counters of longer windows (login, register limits).
func TestHitCleanupKeepsLongerWindows(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	orig := now
	defer func() { now = orig }()
	// A moment where a minute window is a cleanup trigger.
	base := time.Unix(1_800_000_000-1_800_000_000%3000, 0)
	now = func() time.Time { return base.Add(10 * time.Second) }

	key := "login-email:" + uniqueEmail()
	for i := 0; i < 2; i++ {
		if ok, err := s.Hit(ctx, key, 2, 15*time.Minute); err != nil || !ok {
			t.Fatalf("hit %d: %v %v", i, ok, err)
		}
	}
	if ok, _ := s.Hit(ctx, key, 2, 15*time.Minute); ok {
		t.Fatal("third hit within the limit window must be refused")
	}
	// First hit of a fresh minute bucket runs the cleanup.
	if _, err := s.Hit(ctx, "ai-burst:"+uniqueEmail(), 8, time.Minute); err != nil {
		t.Fatal(err)
	}
	if ok, _ := s.Hit(ctx, key, 2, 15*time.Minute); ok {
		t.Fatal("the 15-minute counter was wiped by the minute-window cleanup")
	}
}
