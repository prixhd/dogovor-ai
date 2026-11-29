package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// KeyRate is a Bank of Russia key rate in effect from a date.
type KeyRate struct {
	From      time.Time `json:"from"`
	BP        int       `json:"bp"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// ListKeyRates returns all rates, oldest first.
func (s *Store) ListKeyRates(ctx context.Context) ([]KeyRate, error) {
	rows, err := s.DB.Query(ctx, `SELECT start_date, rate_bp, updated_at FROM key_rates ORDER BY start_date`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (KeyRate, error) {
		var k KeyRate
		err := r.Scan(&k.From, &k.BP, &k.UpdatedAt)
		return k, err
	})
}

// UpsertKeyRate sets the rate that starts on a date.
func (s *Store) UpsertKeyRate(ctx context.Context, from time.Time, bp int, by uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO key_rates (start_date, rate_bp, updated_by) VALUES ($1, $2, $3)
		ON CONFLICT (start_date) DO UPDATE SET rate_bp = $2, updated_by = $3, updated_at = now()`, from, bp, by)
	return err
}

// DeleteKeyRate removes the rate that starts on a date.
func (s *Store) DeleteKeyRate(ctx context.Context, from time.Time) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM key_rates WHERE start_date = $1`, from)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// SeedKeyRates fills the table once (first start), in one transaction with
// the «seeded» flag; later edits, including deletions, are the admin's.
func (s *Store) SeedKeyRates(ctx context.Context, rates map[time.Time]int) (int, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO app_flags (key) VALUES ('key_rates_seeded') ON CONFLICT DO NOTHING`)
	if err != nil || tag.RowsAffected() == 0 {
		return 0, err
	}
	n := 0
	for from, bp := range rates {
		t, err := tx.Exec(ctx, `INSERT INTO key_rates (start_date, rate_bp) VALUES ($1, $2) ON CONFLICT DO NOTHING`, from, bp)
		if err != nil {
			return 0, err
		}
		n += int(t.RowsAffected())
	}
	return n, tx.Commit(ctx)
}

// KeyRate returns the rate starting on a date.
func (s *Store) KeyRate(ctx context.Context, from time.Time) (int, error) {
	var bp int
	err := s.DB.QueryRow(ctx, `SELECT rate_bp FROM key_rates WHERE start_date = $1`, from).Scan(&bp)
	return bp, notFound(err)
}

// KeyRatesEditedAt is the time of the latest admin change (zero if none).
func (s *Store) KeyRatesEditedAt(ctx context.Context) (time.Time, error) {
	var t *time.Time
	err := s.DB.QueryRow(ctx, `SELECT max(updated_at) FROM key_rates WHERE updated_by IS NOT NULL`).Scan(&t)
	if err != nil || t == nil {
		return time.Time{}, err
	}
	return *t, nil
}
