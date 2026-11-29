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

// SeedKeyRates fills an empty table (first start); later edits are the admin's.
func (s *Store) SeedKeyRates(ctx context.Context, rates map[time.Time]int) (int, error) {
	var n int
	if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM key_rates`).Scan(&n); err != nil || n > 0 {
		return 0, err
	}
	b := &pgx.Batch{}
	for from, bp := range rates {
		b.Queue(`INSERT INTO key_rates (start_date, rate_bp) VALUES ($1, $2) ON CONFLICT DO NOTHING`, from, bp)
	}
	return len(rates), s.DB.SendBatch(ctx, b).Close()
}
