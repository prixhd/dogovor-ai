package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/calc"
)

// ErrRatesStale: a newer check read the court's calculator after the one
// the admin saw; they must look again before applying.
var ErrRatesStale = errors.New("a newer check read the court's rates")

// ErrRatesChanged: the rates were applied while a check was running; its
// outcome is dropped.
var ErrRatesChanged = errors.New("rates applied during the check")

// DutyRatesState is what the site counts the state duty by and how the
// last check against the arbitration court's calculator went. Status uses
// the requisites' values: ok, mismatch, check_failed.
type DutyRatesState struct {
	Ours      calc.DutyRates   `json:"ours"`
	Seen      *calc.CourtRates `json:"seen"`
	Status    string           `json:"status"`
	FailCount int              `json:"failCount"`
	CheckedAt *time.Time       `json:"checkedAt"`
	// SeenAt: when the check read Seen; a failed check leaves it.
	SeenAt *time.Time `json:"seenAt"`
	// MatchedAt: the last check that found our rates on the court's site.
	MatchedAt   *time.Time `json:"matchedAt"`
	ConfirmedAt *time.Time `json:"confirmedAt"`
}

// Changed tells whether the court's calculator shows other rates than ours
// (the calculator then warns its users).
func (s DutyRatesState) Changed() bool { return s.Status == RequisitesMismatch }

// ApplyCourtRates is ours with the court's arbitration scale and fixed
// sums; the general courts' scale is not on the court's calculator and
// stays.
func ApplyCourtRates(ours calc.DutyRates, court calc.CourtRates) calc.DutyRates {
	ours.Arbitration, ours.Fixed = court.Arbitration, court.Fixed
	return ours
}

const dutyRatesCols = `ours, seen, status, fail_count, checked_at, seen_at, matched_at, confirmed_at`

func scanDutyRates(row pgx.Row) (DutyRatesState, error) {
	var st DutyRatesState
	err := row.Scan(&st.Ours, &st.Seen, &st.Status, &st.FailCount, &st.CheckedAt, &st.SeenAt, &st.MatchedAt, &st.ConfirmedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, ErrNotFound
	}
	return st, err
}

// GetDutyRates returns the rates and the state of their check.
func (s *Store) GetDutyRates(ctx context.Context) (DutyRatesState, error) {
	return scanDutyRates(s.DB.QueryRow(ctx, `SELECT `+dutyRatesCols+` FROM duty_rates WHERE id = 'current'`))
}

// SaveDutyRatesCheck stores the outcome of a check (seen, status, fail
// count, times); our rates change only by ConfirmDutyRates. st.ConfirmedAt
// is what the check read: if an admin applied rates since, the outcome is
// stale and ErrRatesChanged is returned.
func (s *Store) SaveDutyRatesCheck(ctx context.Context, st DutyRatesState) error {
	tag, err := s.DB.Exec(ctx, `UPDATE duty_rates SET seen = $1, status = $2, fail_count = $3, checked_at = $4, matched_at = $5, seen_at = $7
		WHERE id = 'current' AND confirmed_at IS NOT DISTINCT FROM $6`,
		st.Seen, st.Status, st.FailCount, st.CheckedAt, st.MatchedAt, st.ConfirmedAt, st.SeenAt)
	if err == nil && tag.RowsAffected() == 0 {
		if _, err := s.GetDutyRates(ctx); err != nil {
			return err
		}
		return ErrRatesChanged
	}
	return err
}

// ConfirmDutyRates applies what the check read on the court's calculator
// at seenAt (ApplyCourtRates). seenAt is the read the admin saw; if a newer
// read has come since, nothing changes and ErrRatesStale is returned.
func (s *Store) ConfirmDutyRates(ctx context.Context, actor uuid.UUID, seenAt time.Time) (DutyRatesState, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return DutyRatesState{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cur, err := scanDutyRates(tx.QueryRow(ctx, `SELECT `+dutyRatesCols+` FROM duty_rates WHERE id = 'current' FOR UPDATE`))
	if err != nil {
		return cur, err
	}
	if cur.Seen == nil {
		return cur, ErrNothingSeen
	}
	// Only a change is confirmed: a click after a confirm or after the
	// check broke comes from a page that no longer shows the state.
	if cur.Status != RequisitesMismatch || cur.SeenAt == nil || !cur.SeenAt.Equal(seenAt) {
		return cur, ErrRatesStale
	}
	st, err := scanDutyRates(tx.QueryRow(ctx, `UPDATE duty_rates SET ours = $1, status = 'ok', fail_count = 0, matched_at = seen_at, confirmed_by = $2, confirmed_at = now()
		WHERE id = 'current' RETURNING `+dutyRatesCols, ApplyCourtRates(cur.Ours, *cur.Seen), actor))
	if err != nil {
		return st, err
	}
	return st, tx.Commit(ctx)
}
