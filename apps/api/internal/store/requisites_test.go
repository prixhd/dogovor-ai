package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

// The server tests change "msk"; these change "mo" only and put it back,
// so the packages can share the test database.
func restoreRequisites(t *testing.T, s *Store, court string) {
	t.Helper()
	before, err := s.GetRequisites(context.Background(), court)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = s.DB.Exec(context.Background(), `UPDATE duty_requisites SET ours = $2, seen = NULL, status = 'ok', fail_count = 0, checked_at = NULL, seen_at = NULL, matched_at = NULL, confirmed_by = NULL, confirmed_at = NULL WHERE court = $1`, court, before.Ours)
	})
}

func TestRequisitesSeeded(t *testing.T) {
	s := newStore(t)
	for court, oktmo := range map[string]string{"msk": "45914000", "mo": "45378000"} {
		st, err := s.GetRequisites(context.Background(), court)
		if err != nil {
			t.Fatal(err)
		}
		if st.Ours.OKTMO != oktmo || st.Ours.KBK != "18210801000011050110" || st.Ours.INN != "7727406020" {
			t.Fatalf("%s: %+v", court, st.Ours)
		}
	}
	if _, err := s.GetRequisites(context.Background(), "spb"); err == nil {
		t.Fatal("unknown court: no error")
	}
}

func TestRequisitesAvailable(t *testing.T) {
	for _, tc := range []struct {
		status string
		fails  int
		want   bool
	}{{RequisitesOK, 0, true}, {RequisitesCheckFailed, 2, true}, {RequisitesCheckFailed, 3, false}, {RequisitesMismatch, 0, false}} {
		if got := (RequisitesState{Status: tc.status, FailCount: tc.fails}).Available(); got != tc.want {
			t.Errorf("%s,%d: %v", tc.status, tc.fails, got)
		}
	}
}

func TestConfirmRequisites(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreRequisites(t, s, "mo")
	admin := newUser(t, s)
	st, _ := s.GetRequisites(ctx, "mo")
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, time.Now()); err == nil {
		t.Fatal("confirmed with nothing read from the court")
	}
	seen := st.Ours
	seen.OKTMO = "1"
	read := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, RequisitesMismatch, &read, &read
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	got, err := s.ConfirmRequisites(ctx, "mo", admin.ID, read)
	if err != nil {
		t.Fatal(err)
	}
	// The accepted requisites are what the check read: they matched then.
	if got.Ours.OKTMO != "1" || got.Status != RequisitesOK || got.FailCount != 0 || got.ConfirmedAt == nil || got.MatchedAt == nil || !got.MatchedAt.Equal(read) {
		t.Fatalf("got %+v", got)
	}
	again, _ := s.GetRequisites(ctx, "mo")
	if again.Ours.OKTMO != "1" || again.Status != RequisitesOK {
		t.Fatalf("not saved: %+v", again)
	}
	if _, err := s.ConfirmRequisites(ctx, "spb", uuid.New(), read); err == nil {
		t.Fatal("unknown court: no error")
	}
}

// The admin confirms the check they saw: a newer check makes the click stale.
func TestConfirmRequisitesStale(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreRequisites(t, s, "mo")
	admin := newUser(t, s)
	st, _ := s.GetRequisites(ctx, "mo")
	seen := st.Ours
	seen.OKTMO = "1"
	shown := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, RequisitesMismatch, &shown, &shown
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	newer := shown.Add(24 * time.Hour)
	seen2 := seen
	seen2.OKTMO = "2"
	st.Seen, st.CheckedAt, st.SeenAt = &seen2, &newer, &newer
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, shown); !errors.Is(err, ErrRequisitesStale) {
		t.Fatalf("stale confirm: %v", err)
	}
	if got, _ := s.GetRequisites(ctx, "mo"); got.Ours.OKTMO == "2" || got.Status != RequisitesMismatch {
		t.Fatalf("stale confirm changed ours: %+v", got)
	}
	if got, err := s.ConfirmRequisites(ctx, "mo", admin.ID, newer); err != nil || got.Ours.OKTMO != "2" {
		t.Fatalf("fresh confirm: %v %+v", err, got)
	}
}

// A check that read the court before the admin confirmed does not overwrite
// the confirmation.
func TestSaveCheckSkipsAfterConfirm(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreRequisites(t, s, "mo")
	admin := newUser(t, s)
	st, _ := s.GetRequisites(ctx, "mo")
	seen := st.Ours
	seen.OKTMO = "1"
	at := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, RequisitesMismatch, &at, &at
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	before, _ := s.GetRequisites(ctx, "mo") // a check starts: confirmed_at as read
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, at); err != nil {
		t.Fatal(err)
	}
	later := at.Add(time.Hour)
	before.Status, before.FailCount, before.CheckedAt = RequisitesCheckFailed, 3, &later
	if err := s.SaveRequisitesCheck(ctx, before); !errors.Is(err, ErrRequisitesChanged) {
		t.Fatalf("save over a confirmation: %v", err)
	}
	if got, _ := s.GetRequisites(ctx, "mo"); got.Status != RequisitesOK {
		t.Fatalf("confirmation overwritten: %+v", got)
	}
}

// As with the rates: a failed check moves checked_at, not the read the
// admin confirms.
func TestConfirmRequisitesByTheReadTime(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreRequisites(t, s, "mo")
	admin := newUser(t, s)
	st, _ := s.GetRequisites(ctx, "mo")
	seen := st.Ours
	seen.OKTMO = "1"
	read := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	failed := read.Add(24 * time.Hour)
	st.Seen, st.Status, st.SeenAt, st.CheckedAt = &seen, RequisitesMismatch, &read, &failed
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, failed); !errors.Is(err, ErrRequisitesStale) {
		t.Fatalf("the failed check's time is not a read: %v", err)
	}
	got, err := s.ConfirmRequisites(ctx, "mo", admin.ID, read)
	if err != nil {
		t.Fatal(err)
	}
	if got.Ours.OKTMO != "1" || got.MatchedAt == nil || !got.MatchedAt.Equal(read) {
		t.Fatalf("got %+v", got)
	}
}

// Confirming is for a change: once the status moved on (confirmed, or the
// check broke since), a click from a page opened earlier is stale, and the
// slip is not turned back on by it.
func TestConfirmRequisitesOnlyFromAChange(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreRequisites(t, s, "mo")
	admin := newUser(t, s)
	st, _ := s.GetRequisites(ctx, "mo")
	seen := st.Ours
	seen.OKTMO = "1"
	read := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	st.Seen, st.Status, st.CheckedAt, st.SeenAt = &seen, RequisitesMismatch, &read, &read
	if err := s.SaveRequisitesCheck(ctx, st); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, read); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, read); !errors.Is(err, ErrRequisitesStale) {
		t.Fatalf("a second click: %v", err)
	}
	cur, _ := s.GetRequisites(ctx, "mo")
	failed := read.Add(72 * time.Hour)
	cur.Status, cur.FailCount, cur.CheckedAt = RequisitesCheckFailed, 3, &failed
	if err := s.SaveRequisitesCheck(ctx, cur); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmRequisites(ctx, "mo", admin.ID, read); !errors.Is(err, ErrRequisitesStale) {
		t.Fatalf("a click after the check broke: %v", err)
	}
	if got, _ := s.GetRequisites(ctx, "mo"); got.Status != RequisitesCheckFailed || got.FailCount != 3 {
		t.Fatalf("the broken check was cleared: %+v", got)
	}
}
