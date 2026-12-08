package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/testutil"
)

func TestApplyResetMFA(t *testing.T) {
	s := store.New(testutil.DB(t)).WithCipher(testutil.DataBox(t))
	ctx := context.Background()
	email := "cli-" + uuid.NewString()[:8] + "@test.ru"
	u, err := s.CreateUser(ctx, email, "Админ", "hash")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetRole(ctx, u.ID, store.RoleAdmin); err != nil {
		t.Fatal(err)
	}
	_ = s.StartMFA(ctx, u.ID, []byte("x"))
	_ = s.EnableMFA(ctx, u.ID, 1, [][]byte{{1}})
	tok, _, _ := s.CreateSession(ctx, u.ID)

	msg, err := apply(ctx, s, " "+strings.ToUpper(email)+" ", "", true)
	if err != nil || !strings.Contains(msg, "2FA сброшена") {
		t.Fatalf("reset: %q %v", msg, err)
	}
	if _, err := s.MFAByUser(ctx, u.ID); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("mfa left: %v", err)
	}
	if _, err := s.SessionByToken(ctx, tok); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("session left: %v", err)
	}
	got, _ := s.UserByID(ctx, u.ID)
	if got.Role != store.RoleAdmin {
		t.Fatalf("role changed: %s", got.Role)
	}
	entries, _ := s.ListAudit(ctx, 50, 0)
	found := false
	for _, e := range entries {
		found = found || (e.Action == "mfa.reset.cli" && e.Target == u.ID.String())
	}
	if !found {
		t.Fatal("no mfa.reset.cli audit entry")
	}
}

func TestApplyUnknownUser(t *testing.T) {
	s := store.New(testutil.DB(t)).WithCipher(testutil.DataBox(t))
	_, err := apply(context.Background(), s, "nobody-"+uuid.NewString()[:8]+"@test.ru", "", true)
	var ue userErr
	if !errors.As(err, &ue) {
		t.Fatalf("want user error, got %v", err)
	}
}
