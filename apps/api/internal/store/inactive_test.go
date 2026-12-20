package store

import (
	"context"
	"errors"
	"testing"
)

func TestInactiveLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newStore(t)
	u := newUser(t, s)
	update := func(set string) {
		t.Helper()
		if _, err := s.DB.Exec(ctx, "UPDATE users SET "+set+" WHERE id=$1", u.ID); err != nil {
			t.Fatal(err)
		}
	}
	age := `active_at=now()-interval '25 months', email_verified_at=now()`
	update(age)
	calls := 0
	check := func(apply, fail bool, days int) {
		t.Helper()
		prev := calls
		r, err := s.ProcessInactive(ctx, apply, func(_ context.Context, email string, n int) error {
			if email != u.Email || days != n {
				t.Fatalf("unexpected notice %d", n)
			}
			calls++
			if fail {
				return errors.New("undeliverable")
			}
			return nil
		})
		if err != nil || (calls != prev) != (days != 0) || (!apply && r.Warnings == 0) {
			t.Fatalf("preview or delivery: %+v %v", r, err)
		}
	}
	check(false, false, 0)
	check(true, true, 30)
	check(true, false, 0)
	if _, _, err := s.CreateSession(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	check(true, false, 0)
	update(age)
	for _, n := range []int{30, 7, 1} {
		check(true, false, n)
		check(true, false, 0)
		update("inactive_sent_at=now()-interval '31 days'")
	}
	check(true, false, 0)
	if _, err := s.UserByID(ctx, u.ID); err != nil {
		t.Fatal("unconfirmed delivery should block deletion", err)
	}
	update("inactive_delivery_verified=true")
	check(true, false, 0)
	if _, err := s.UserByID(ctx, u.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("account remained: %v", err)
	}
}
