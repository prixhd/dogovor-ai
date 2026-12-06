package store

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/calc"
	"github.com/dogovor-ai/api/internal/testutil"
)

// The rates row is shared with the server tests, which run at the same
// time: tests that change it take the row's lock and put it back (these
// confirm the seed's own rates, so ours never changes here).
func restoreDutyRates(t *testing.T, s *Store) {
	t.Helper()
	testutil.LockDutyRates(t, s.DB)
	// Also first: an interrupted run may have left the row changed.
	reset := func() {
		_, _ = s.DB.Exec(context.Background(), `UPDATE duty_rates SET ours = $1, seen = NULL, status = 'ok', fail_count = 0, checked_at = NULL, seen_at = NULL, matched_at = NULL, confirmed_by = NULL, confirmed_at = NULL`, calc.DefaultDutyRates())
	}
	reset()
	t.Cleanup(reset)
}

// The migration seeds exactly calc/rates_default.json (the web tests and
// the shared cases count by that file).
func TestDutyRatesSeededFromDefaults(t *testing.T) {
	s := newStore(t)
	testutil.LockDutyRates(t, s.DB)
	st, err := s.GetDutyRates(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(st.Ours, calc.DefaultDutyRates()) {
		t.Fatalf("seed differs from rates_default.json:\n%+v", st.Ours)
	}
}

func courtSeed() calc.CourtRates {
	d := calc.DefaultDutyRates()
	return calc.CourtRates{Arbitration: d.Arbitration, Fixed: d.Fixed}
}

func TestConfirmDutyRates(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreDutyRates(t, s)
	admin := newUser(t, s)
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, time.Now()); !errors.Is(err, ErrNothingSeen) {
		t.Fatalf("nothing read yet: %v", err)
	}
	cur, _ := s.GetDutyRates(ctx)
	seen := courtSeed()
	checked := time.Now().Add(-time.Minute).Truncate(time.Microsecond)
	next := cur
	next.Seen, next.Status, next.CheckedAt, next.SeenAt = &seen, RequisitesMismatch, &checked, &checked
	if err := s.SaveDutyRatesCheck(ctx, next); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, checked.Add(-time.Hour)); !errors.Is(err, ErrRatesStale) {
		t.Fatalf("an older check than the last: %v", err)
	}
	got, err := s.ConfirmDutyRates(ctx, admin.ID, checked)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != RequisitesOK || got.FailCount != 0 || got.ConfirmedAt == nil || got.MatchedAt == nil || !got.MatchedAt.Equal(checked) {
		t.Fatalf("after confirm: %+v", got)
	}
	if !reflect.DeepEqual(got.Ours, calc.DefaultDutyRates()) {
		t.Fatalf("confirm takes the court's arbitration scale and fixed sums, keeps general: %+v", got.Ours)
	}
	// A check that read the row before the confirm is dropped.
	stale := next
	stale.Status = RequisitesCheckFailed
	if err := s.SaveDutyRatesCheck(ctx, stale); !errors.Is(err, ErrRatesChanged) {
		t.Fatalf("a check from before the confirm: %v", err)
	}
}

// Confirming replaces the arbitration scale and the fixed sums with what
// the court shows and keeps the general courts' scale (not on the court's
// calculator). Pure: the SQL does the same, see TestConfirmDutyRates.
func TestApplyCourtRates(t *testing.T) {
	seen := courtSeed()
	seen.Arbitration.Cap = 12_000_000
	seen.Fixed = map[string]map[string]float64{"appeal": {"person": 1, "org": 2}, "cassation": {"person": 1, "org": 2}, "supreme": {"person": 1, "org": 2}, "nonproperty": {"person": 1, "org": 2}}
	got := ApplyCourtRates(calc.DefaultDutyRates(), seen)
	if got.Arbitration.Cap != 12_000_000 || got.Fixed["appeal"]["org"] != 2 || !reflect.DeepEqual(got.General, calc.DefaultDutyRates().General) {
		t.Fatalf("%+v", got)
	}
}

// A failed check after a read moves only checked_at: the admin's page,
// opened on the read, still confirms, and the match is the read's time.
func TestConfirmDutyRatesByTheReadTime(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreDutyRates(t, s)
	admin := newUser(t, s)
	cur, _ := s.GetDutyRates(ctx)
	seen := courtSeed()
	read := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	failed := read.Add(24 * time.Hour)
	next := cur
	next.Seen, next.Status, next.SeenAt, next.CheckedAt = &seen, RequisitesMismatch, &read, &failed
	if err := s.SaveDutyRatesCheck(ctx, next); err != nil {
		t.Fatal(err)
	}
	if got, _ := s.GetDutyRates(ctx); got.SeenAt == nil || !got.SeenAt.Equal(read) || !got.CheckedAt.Equal(failed) {
		t.Fatalf("saved %+v", got)
	}
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, failed); !errors.Is(err, ErrRatesStale) {
		t.Fatalf("the failed check's time is not a read: %v", err)
	}
	got, err := s.ConfirmDutyRates(ctx, admin.ID, read)
	if err != nil {
		t.Fatal(err)
	}
	if got.MatchedAt == nil || !got.MatchedAt.Equal(read) {
		t.Fatalf("matched at %v, want the read's %v", got.MatchedAt, read)
	}
}

// As with the requisites: only a change is confirmed.
func TestConfirmDutyRatesOnlyFromAChange(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	restoreDutyRates(t, s)
	admin := newUser(t, s)
	cur, _ := s.GetDutyRates(ctx)
	seen := courtSeed()
	read := time.Date(2026, 12, 6, 3, 0, 0, 0, time.UTC)
	next := cur
	next.Seen, next.Status, next.SeenAt, next.CheckedAt = &seen, RequisitesMismatch, &read, &read
	if err := s.SaveDutyRatesCheck(ctx, next); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, read); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, read); !errors.Is(err, ErrRatesStale) {
		t.Fatalf("a second click: %v", err)
	}
	after, _ := s.GetDutyRates(ctx)
	failed := read.Add(72 * time.Hour)
	after.Status, after.FailCount, after.CheckedAt = RequisitesCheckFailed, 3, &failed
	if err := s.SaveDutyRatesCheck(ctx, after); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ConfirmDutyRates(ctx, admin.ID, read); !errors.Is(err, ErrRatesStale) {
		t.Fatalf("a click after the check broke: %v", err)
	}
}
