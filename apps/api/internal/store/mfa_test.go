package store

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/auth"
	"github.com/dogovor-ai/api/internal/testutil"
)

func newUser(t *testing.T, s *Store) User {
	t.Helper()
	u, err := s.CreateUser(context.Background(), uniqueEmail(), "Сотрудник", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestMFALifecycle(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	if _, err := s.MFAByUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("no mfa yet: %v", err)
	}
	if err := s.StartMFA(ctx, u.ID, []byte("one")); err != nil {
		t.Fatal(err)
	}
	if err := s.StartMFA(ctx, u.ID, []byte("two")); err != nil {
		t.Fatal(err)
	}
	m, err := s.MFAByUser(ctx, u.ID)
	if err != nil || m.EnabledAt != nil || !bytes.Equal(m.SecretEnc, []byte("two")) {
		t.Fatalf("pending: %+v %v", m, err)
	}
	if err := s.EnableMFA(ctx, u.ID, 100, [][]byte{{1}, {2}}); err != nil {
		t.Fatal(err)
	}
	if err := s.StartMFA(ctx, u.ID, []byte("three")); !errors.Is(err, ErrConflict) {
		t.Fatalf("start after enable: %v", err)
	}
	if err := s.EnableMFA(ctx, u.ID, 101, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("enable twice: %v", err)
	}
	m, _ = s.MFAByUser(ctx, u.ID)
	if m.EnabledAt == nil || m.LastStep != 100 {
		t.Fatalf("enabled: %+v", m)
	}
	if ok, err := s.AdvanceMFAStep(ctx, u.ID, 100); err != nil || ok {
		t.Fatalf("replayed step accepted: %v %v", ok, err)
	}
	if ok, err := s.AdvanceMFAStep(ctx, u.ID, 101); err != nil || !ok {
		t.Fatalf("next step rejected: %v %v", ok, err)
	}
	rows, _, err := s.ListUsers(ctx, u.Email, 10, 0)
	if err != nil || len(rows) != 1 || !rows[0].MFA {
		t.Fatalf("user list mfa flag: %+v %v", rows, err)
	}
}

func TestBackupCodeSingleUse(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	_ = s.StartMFA(ctx, u.ID, []byte("x"))
	hashes := make([][]byte, 10)
	for i := range hashes {
		hashes[i] = []byte{byte(i), 7}
	}
	if err := s.EnableMFA(ctx, u.ID, 1, hashes); err != nil {
		t.Fatal(err)
	}
	left, ok, err := s.UseBackupCode(ctx, u.ID, hashes[3])
	if err != nil || !ok || left != 9 {
		t.Fatalf("use: %d %v %v", left, ok, err)
	}
	if _, ok, _ := s.UseBackupCode(ctx, u.ID, hashes[3]); ok {
		t.Fatal("used code accepted again")
	}
	other := newUser(t, s)
	if _, ok, _ := s.UseBackupCode(ctx, other.ID, hashes[4]); ok {
		t.Fatal("another user's code accepted")
	}
	if err := s.ReplaceBackupCodes(ctx, u.ID, [][]byte{{9}}); err != nil {
		t.Fatal(err)
	}
	if n, _ := s.BackupCodesLeft(ctx, u.ID); n != 1 {
		t.Fatalf("left after replace %d", n)
	}
	if _, ok, _ := s.UseBackupCode(ctx, u.ID, hashes[4]); ok {
		t.Fatal("replaced code accepted")
	}
}

func TestResetMFADeletesSessions(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	_ = s.StartMFA(ctx, u.ID, []byte("x"))
	_ = s.EnableMFA(ctx, u.ID, 1, [][]byte{{1}})
	tok, _, _ := s.CreateSession(ctx, u.ID)
	if err := s.ResetMFA(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MFAByUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("mfa left: %v", err)
	}
	if n, _ := s.BackupCodesLeft(ctx, u.ID); n != 0 {
		t.Fatalf("codes left %d", n)
	}
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session survived reset: %v", err)
	}
}

func TestConfirmSessionMFARotatesToken(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	tok, _, _ := s.CreateSession(ctx, u.ID)
	sess, _ := s.SessionByToken(ctx, tok)
	if sess.MFAAt != nil || !bytes.Equal(sess.TokenHash, auth.HashToken(tok)) {
		t.Fatalf("fresh session: %+v", sess)
	}
	at := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	newTok, csrf, err := s.ConfirmSessionMFA(ctx, sess.TokenHash, u.ID, at)
	if err != nil || newTok == tok || csrf == "" {
		t.Fatalf("confirm: %v", err)
	}
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, ErrNotFound) {
		t.Fatal("old token still valid")
	}
	got, err := s.SessionByToken(ctx, newTok)
	if err != nil || got.MFAAt == nil || !got.MFAAt.Equal(at) {
		t.Fatalf("new session: %+v %v", got, err)
	}
	other := newUser(t, s)
	if _, _, err := s.ConfirmSessionMFA(ctx, got.TokenHash, other.ID, at); !errors.Is(err, ErrNotFound) {
		t.Fatalf("someone else's session confirmed: %v", err)
	}
}

func TestRoleChangeClearsConfirmation(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	changes := []struct {
		name   string
		change func() error
	}{
		{"SetRole", func() error { _, err := s.SetRole(ctx, u.ID, RoleEditor); return err }},
		{"SetRoleByEmail", func() error { _, err := s.SetRoleByEmail(ctx, u.Email, RoleAdmin); return err }},
		{"AdminUpdateUser", func() error { r := RoleLawyer; _, err := s.AdminUpdateUser(ctx, u.ID, u.ID, &r, nil); return err }},
	}
	for _, c := range changes {
		tok, _, _ := s.CreateSession(ctx, u.ID)
		sess, _ := s.SessionByToken(ctx, tok)
		tok, _, err := s.ConfirmSessionMFA(ctx, sess.TokenHash, u.ID, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		if err := c.change(); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got, err := s.SessionByToken(ctx, tok); err != nil || got.MFAAt != nil {
			t.Fatalf("%s kept the confirmation: %+v %v", c.name, got, err)
		}
	}
}

func TestDropMFAKeepsSessions(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u := newUser(t, s)
	_ = s.StartMFA(ctx, u.ID, []byte("x"))
	_ = s.EnableMFA(ctx, u.ID, 1, [][]byte{{1}})
	tok, _, _ := s.CreateSession(ctx, u.ID)
	if err := s.DropMFA(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.MFAByUser(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatal("enrolment left")
	}
	if _, err := s.SessionByToken(ctx, tok); err != nil {
		t.Fatalf("session dropped: %v", err)
	}
}
