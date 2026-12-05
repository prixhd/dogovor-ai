package store

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestEmailTokensVerifyAndReset(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	if _, err := s.DB.Exec(ctx, `UPDATE users SET email_verified_at = NULL WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	old, _ := s.IssueEmailToken(ctx, u.ID, TokenVerify, time.Hour)
	tok, err := s.IssueEmailToken(ctx, u.ID, TokenVerify, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.VerifyEmail(ctx, old, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("an earlier link still works")
	}
	if _, err := s.VerifyEmail(ctx, "forged", u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("forged token accepted")
	}
	other := newUser(t, s)
	if _, err := s.VerifyEmail(ctx, tok, other.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("another user confirmed with this link")
	}
	if tu, err := s.TokenUser(ctx, tok, TokenVerify); err != nil || tu.ID != u.ID {
		t.Fatalf("a foreign attempt spent the token: %v", err)
	}
	got, err := s.VerifyEmail(ctx, tok, u.ID)
	if err != nil || got.EmailVerifiedAt == nil {
		t.Fatalf("verify: %+v %v", got, err)
	}
	if _, err := s.VerifyEmail(ctx, tok, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("token used twice")
	}
	if _, err := s.ResetPassword(ctx, tok, "h"); !errors.Is(err, ErrNotFound) {
		t.Fatal("verify token accepted for reset")
	}

	sess, _, _ := s.CreateSession(ctx, u.ID)
	expired, _ := s.IssueEmailToken(ctx, u.ID, TokenReset, -time.Minute)
	if _, err := s.ResetPassword(ctx, expired, "h"); !errors.Is(err, ErrNotFound) {
		t.Fatal("expired token accepted")
	}
	reset, _ := s.IssueEmailToken(ctx, u.ID, TokenReset, time.Hour)
	got, err = s.ResetPassword(ctx, reset, "new-hash")
	if err != nil || got.PasswordHash == nil || *got.PasswordHash != "new-hash" {
		t.Fatalf("reset: %+v %v", got, err)
	}
	if _, err := s.SessionByToken(ctx, sess); !errors.Is(err, ErrNotFound) {
		t.Fatal("session survived the password reset")
	}
}

func TestYandexTakesOverUnconfirmedAccount(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := uniqueEmail()
	squatter, _ := s.CreateUser(ctx, email, "Чужой", "attacker-hash") // new accounts start unconfirmed
	sess, _, _ := s.CreateSession(ctx, squatter.ID)
	u, event, err := s.UpsertYandexUser(ctx, "ya-"+uuid.NewString(), email, "Владелец")
	if err != nil || event != YandexTakeover {
		t.Fatalf("takeover: %q %v", event, err)
	}
	if u.ID != squatter.ID || u.PasswordHash != nil || u.EmailVerifiedAt == nil {
		t.Fatalf("takeover: %+v", u)
	}
	if _, err := s.SessionByToken(ctx, sess); !errors.Is(err, ErrNotFound) {
		t.Fatal("the squatter's session survived")
	}

	// A confirmed account is linked as it is.
	email2 := uniqueEmail()
	owner, _ := s.CreateUser(ctx, email2, "Анна", "hash")
	_, _ = s.DB.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, owner.ID)
	keep, _, _ := s.CreateSession(ctx, owner.ID)
	u, event, err = s.UpsertYandexUser(ctx, "ya-"+uuid.NewString(), email2, "Анна")
	if err != nil || event != YandexLinked || u.ID != owner.ID || u.PasswordHash == nil {
		t.Fatalf("link: %+v %v", u, err)
	}
	if _, err := s.SessionByToken(ctx, keep); err != nil {
		t.Fatal("linking a confirmed account ended its sessions")
	}

	// A new Yandex user is confirmed and has accepted the terms.
	n, event, err := s.UpsertYandexUser(ctx, "ya-"+uuid.NewString(), uniqueEmail(), "Новый")
	if err != nil || event != YandexCreated || n.EmailVerifiedAt == nil {
		t.Fatalf("new: %+v %q %v", n, event, err)
	}
	none, _, err := s.UpsertYandexUser(ctx, "ya-"+uuid.NewString(), "", "Без почты")
	if err != nil || !strings.HasSuffix(none.Email, "@users.invalid") {
		t.Fatalf("no address: %+v %v", none, err)
	}
}

func TestDeleteAccountRemovesEverything(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	_, _ = s.CreateParty(ctx, u.ID, "person", "Карточка", map[string]string{"passport": "4510 1"})
	_, _ = s.CreateDocument(ctx, u.ID, "trudovoy", 1, "Документ", nil, nil)
	_, _, _ = s.CreateSession(ctx, u.ID)
	_, _ = s.IssueEmailToken(ctx, u.ID, TokenVerify, time.Hour)
	_, _, _ = s.TakeDaily(ctx, "user:"+u.ID.String(), "ai", 10)
	if err := s.DeleteAccount(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = s.DB.QueryRow(ctx, `SELECT (SELECT count(*) FROM users WHERE id = $1) + (SELECT count(*) FROM parties WHERE owner_id = $1) +
		(SELECT count(*) FROM documents WHERE owner_id = $1) + (SELECT count(*) FROM sessions WHERE user_id = $1) +
		(SELECT count(*) FROM email_tokens WHERE user_id = $1) + (SELECT count(*) FROM usage_counters WHERE subject = 'user:' || $1::text)`, u.ID).Scan(&left)
	if left != 0 {
		t.Fatalf("%d rows left", left)
	}
	if err := s.DeleteAccount(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}

func TestCleanup(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	live, _, _ := s.CreateSession(ctx, u.ID)
	dead, _, _ := s.CreateSession(ctx, u.ID)
	_, _ = s.DB.Exec(ctx, `UPDATE sessions SET expires_at = now() - interval '1 minute' WHERE token_hash = sha256($1::bytea)`, []byte(dead))
	_, _ = s.DB.Exec(ctx, `INSERT INTO usage_counters (subject, kind, day, count) VALUES ($1, 'ai', current_date - 120, 3)`, "user:"+u.ID.String())
	r, err := s.Cleanup(ctx)
	if err != nil || r.Sessions < 1 || r.Counters < 1 {
		t.Fatalf("cleanup: %+v %v", r, err)
	}
	if _, err := s.SessionByToken(ctx, live); err != nil {
		t.Fatal("live session removed")
	}
}

// A mail job for the user (a foreign key to users, so a KEY SHARE lock on the
// row) must not make issuing a link wait.
func TestIssueEmailTokenDoesNotWaitForKeyShare(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR KEY SHARE`, u.ID); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := s.IssueEmailToken(short, u.ID, TokenVerify, time.Hour); err != nil {
		t.Fatalf("issuing a link waited for a key share lock: %v", err)
	}
}

// Two links issued at once still wait for each other: one valid link at a time.
func TestIssueEmailTokenWaitsForAnotherIssue(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, u.ID); err != nil {
		t.Fatal(err)
	}
	short, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
	defer cancel()
	if _, err := s.IssueEmailToken(short, u.ID, TokenVerify, time.Hour); err == nil {
		t.Fatal("a link was issued while another issue held the user row")
	}
}
