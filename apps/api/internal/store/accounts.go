package store

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/auth"
)

// Kinds of one-time email links.
const (
	TokenVerify = "verify"
	TokenReset  = "reset"
)

// IssueEmailToken creates a one-time link token; earlier unused tokens of
// the same kind stop working. Only the hash is stored.
func (s *Store) IssueEmailToken(ctx context.Context, userID uuid.UUID, kind string, ttl time.Duration) (string, error) {
	token := auth.NewToken()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND kind = $2 AND used_at IS NULL`, userID, kind); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_tokens (token_hash, user_id, kind, expires_at) VALUES ($1, $2, $3, $4)`,
			auth.HashToken(token), userID, kind, time.Now().Add(ttl))
		return err
	})
	return token, err
}

// useToken spends a valid token in tx and returns its user.
func useToken(ctx context.Context, tx pgx.Tx, token, kind string) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE email_tokens SET used_at = now()
		WHERE token_hash = $1 AND kind = $2 AND used_at IS NULL AND expires_at > now() RETURNING user_id`,
		auth.HashToken(token), kind).Scan(&id)
	return id, notFound(err)
}

// VerifyEmail confirms the address of the token's user.
func (s *Store) VerifyEmail(ctx context.Context, token string) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := useToken(ctx, tx, token, TokenVerify)
		if err != nil {
			return err
		}
		u, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1 RETURNING `+userCols, id))
		return err
	})
	return u, err
}

// ResetPassword sets a new password hash for the token's user, confirms the
// address (the link proved it) and ends every session.
func (s *Store) ResetPassword(ctx context.Context, token, hash string) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := useToken(ctx, tx, token, TokenReset)
		if err != nil {
			return err
		}
		if u, err = scanUser(tx.QueryRow(ctx, `UPDATE users SET password_hash = $2, email_verified_at = COALESCE(email_verified_at, now())
			WHERE id = $1 RETURNING `+userCols, id, hash)); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND kind = 'reset' AND used_at IS NULL`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
		return err
	})
	return u, err
}

// DeleteUserSessions signs the user out on every device.
func (s *Store) DeleteUserSessions(ctx context.Context, userID uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}

// DeleteAccount removes the user; documents, cards, AI history, sessions,
// second factor and email tokens go with it (ON DELETE CASCADE), quota
// counters are removed here. The audit log keeps entries without the actor.
func (s *Store) DeleteAccount(ctx context.Context, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM usage_counters WHERE subject = $1`, "user:"+userID.String()); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
		if err == nil && tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return err
	})
}

// CleanupResult counts what Cleanup removed.
type CleanupResult struct{ Sessions, Tokens, Counters int64 }

// Cleanup removes expired sessions, spent or expired email tokens and quota
// counters older than 90 days.
func (s *Store) Cleanup(ctx context.Context) (CleanupResult, error) {
	var r CleanupResult
	tag, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
	if err != nil {
		return r, err
	}
	r.Sessions = tag.RowsAffected()
	tag, err = s.DB.Exec(ctx, `DELETE FROM email_tokens WHERE expires_at < now() - interval '1 day' OR used_at < now() - interval '1 day'`)
	if err != nil {
		return r, err
	}
	r.Tokens = tag.RowsAffected()
	tag, err = s.DB.Exec(ctx, `DELETE FROM usage_counters WHERE day < (now() AT TIME ZONE 'utc')::date - 90`)
	if err != nil {
		return r, err
	}
	r.Counters = tag.RowsAffected()
	return r, nil
}
