package store

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// A delayed run must never shorten the user's notice period.
const inactivityDue = ` FROM users u WHERE role='user' AND blocked_at IS NULL
 AND email_verified_at IS NOT NULL AND inactive_failed_at IS NULL
 AND active_at + interval '24 months' <= now() + interval '30 days'
 AND NOT EXISTS (SELECT 1 FROM lawyer_requests r WHERE r.user_id=u.id AND r.status <> 'closed')
 AND CASE inactive_stage
 WHEN 0 THEN true
 WHEN 1 THEN inactive_sent_at <= now() - interval '23 days'
 WHEN 2 THEN inactive_sent_at <= now() - interval '6 days'
 WHEN 3 THEN inactive_sent_at <= now() - interval '1 day' AND inactive_delivery_verified
 AND active_at + interval '24 months' <= now()
 ELSE false END`

type InactivityResult struct{ Warnings, Deletions, Held int }

// ProcessInactive previews all eligible accounts and optionally handles a bounded batch.
// Failed sends and unconfirmed deliveries need operator review. SMTP acceptance
// by itself cannot authorize account deletion.
func (s *Store) ProcessInactive(ctx context.Context, apply bool, warn func(context.Context, string, int) error) (InactivityResult, error) {
	var r InactivityResult
	err := s.DB.QueryRow(ctx, `SELECT count(*) FILTER (WHERE inactive_stage<3), count(*) FILTER (WHERE inactive_stage=3),
 (SELECT count(*) FROM users WHERE inactive_failed_at IS NOT NULL OR (inactive_stage=3 AND NOT inactive_delivery_verified))`+inactivityDue).Scan(&r.Warnings, &r.Deletions, &r.Held)
	if err != nil || !apply {
		return r, err
	}
	for i := 0; i < min(100, r.Warnings+r.Deletions); i++ {
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			var id uuid.UUID
			var stage int
			if err := tx.QueryRow(ctx, `SELECT id,inactive_stage`+inactivityDue+` ORDER BY active_at,id LIMIT 1 FOR UPDATE SKIP LOCKED`).Scan(&id, &stage); err != nil {
				return err
			}
			if stage == 3 {
				return deleteAccountTx(ctx, tx, id)
			}
			u, err := s.scanUser(tx.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id=$1`, id))
			if err != nil {
				return err
			}
			if err = warn(ctx, u.Email, [3]int{30, 7, 1}[stage]); err != nil {
				r.Held++
				_, err = tx.Exec(ctx, `UPDATE users SET inactive_failed_at=now() WHERE id=$1`, id)
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE users SET inactive_stage=inactive_stage+1,inactive_sent_at=clock_timestamp() WHERE id=$1`, id)
			return err
		})
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return r, err
		}
	}
	return r, nil
}
