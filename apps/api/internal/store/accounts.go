package store

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/auth"
)

// Kinds of one-time email links.
const (
	TokenVerify = "verify"
	TokenReset  = "reset"
	// TokenMFAEnroll opens the first 2FA enrolment of a staff member.
	TokenMFAEnroll = "mfa_enroll"
)

// IssueEmailToken creates a one-time link token; earlier unused tokens of
// the same kind stop working. Only the hash is stored.
func (s *Store) IssueEmailToken(ctx context.Context, userID uuid.UUID, kind string, ttl time.Duration) (string, error) {
	token := auth.NewToken()
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// The user row lock serialises concurrent requests: one valid link at a
		// time. NO KEY UPDATE still excludes itself but not the KEY SHARE lock
		// a foreign key check takes (a mail job queued for this user).
		if _, err := tx.Exec(ctx, `SELECT 1 FROM users WHERE id = $1 FOR NO KEY UPDATE`, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND kind = $2 AND used_at IS NULL`, userID, kind); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `INSERT INTO email_tokens (token_hash, user_id, kind, expires_at) VALUES ($1, $2, $3, $4)`,
			auth.HashToken(token), userID, kind, time.Now().Add(ttl))
		return err
	})
	return token, err
}

// useToken spends a valid token in tx and returns its user. With owner set,
// only that user's token is accepted (and a foreign token is not spent).
func useToken(ctx context.Context, tx pgx.Tx, token, kind string, owner uuid.UUID) (uuid.UUID, error) {
	var id uuid.UUID
	err := tx.QueryRow(ctx, `UPDATE email_tokens SET used_at = now()
		WHERE token_hash = $1 AND kind = $2 AND used_at IS NULL AND expires_at > now() AND ($3::uuid IS NULL OR user_id = $3)
		RETURNING user_id`, auth.HashToken(token), kind, nullUUID(owner)).Scan(&id)
	return id, notFound(err)
}

func nullUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// SpendToken uses up a valid token of the owner (uuid.Nil: any user).
func (s *Store) SpendToken(ctx context.Context, token, kind string, owner uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		_, err := useToken(ctx, tx, token, kind, owner)
		return err
	})
}

// TokenUser returns the user of a valid, unused token without spending it.
func (s *Store) TokenUser(ctx context.Context, token, kind string) (User, error) {
	return s.scanUser(s.DB.QueryRow(ctx, `SELECT `+prefixed("u.", userCols)+` FROM email_tokens t JOIN users u ON u.id = t.user_id
		WHERE t.token_hash = $1 AND t.kind = $2 AND t.used_at IS NULL AND t.expires_at > now()`, auth.HashToken(token), kind))
}

// VerifyEmail confirms the address of the signed-in user with a link sent
// to that user: opening someone else's link (or a mail scanner following it)
// confirms nothing.
func (s *Store) VerifyEmail(ctx context.Context, token string, userID uuid.UUID) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := useToken(ctx, tx, token, TokenVerify, userID)
		if err != nil {
			return err
		}
		u, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET email_verified_at = COALESCE(email_verified_at, now()) WHERE id = $1 RETURNING `+userCols, id))
		return err
	})
	return u, err
}

// ResetPassword sets a new password hash for the token's user, confirms the
// address (the link proved it) and ends every session.
func (s *Store) ResetPassword(ctx context.Context, token, hash string) (User, error) {
	var u User
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		id, err := useToken(ctx, tx, token, TokenReset, uuid.Nil)
		if err != nil {
			return err
		}
		if u, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET password_hash = $2, email_verified_at = COALESCE(email_verified_at, now())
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
		return deleteAccountTx(ctx, tx, userID)
	})
}

func deleteAccountTx(ctx context.Context, tx pgx.Tx, userID uuid.UUID) error {
	var exists bool
	if err := tx.QueryRow(ctx, `SELECT true FROM users WHERE id = $1 FOR UPDATE`, userID).Scan(&exists); err != nil {
		return notFound(err)
	}
	// Logged in the same transaction; the entry keeps no address and its
	// actor becomes empty with the account.
	if _, err := tx.Exec(ctx, `INSERT INTO admin_audit (id, actor_id, action, target, details) VALUES ($1, $2, 'user.delete', $3, '{}')`,
		newID(), userID, userID.String()); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM usage_counters WHERE subject = $1`, "user:"+userID.String()); err != nil {
		return err
	}
	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, userID)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// CleanupResult counts what Cleanup removed.
type CleanupResult struct{ Sessions, Tokens, Counters, Buckets, Mail, Drafts, Feedback int64 }

// DraftTTL: an autosaved draft nobody changed for this long is deleted
// (owner, 09.12): it holds personal data the person never came back to.
const DraftTTL = "30 days"

// Cleanup removes expired sessions, spent or expired email tokens, quota
// counters older than 90 days, abandoned drafts and year-old AI ratings.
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
	// Rate-limit windows older than a day (Hit also trims them, but only
	// while traffic comes).
	tag, err = s.DB.Exec(ctx, `DELETE FROM rate_buckets WHERE bucket < extract(epoch FROM now())::bigint - $1`, rateKeep)
	if err != nil {
		return r, err
	}
	r.Buckets = tag.RowsAffected()
	// Preserve review holds and exhausted warnings for unchanged requests.
	tag, err = s.DB.Exec(ctx, `DELETE FROM mail_jobs j WHERE failed_at < now() - interval '7 days'
 AND last_error IS DISTINCT FROM 'restore_review'
 AND (kind <> 'closing_warning' OR NOT EXISTS (
 SELECT FROM lawyer_requests r WHERE r.id=j.request_id AND r.updated_at=j.warning_version AND r.status='answered'))`)
	if err != nil {
		return r, err
	}
	r.Mail = tag.RowsAffected()
	// Abandoned drafts; one under an open lawyer request stays (the lawyer
	// is still working on it).
	tag, err = s.DB.Exec(ctx, `DELETE FROM documents d WHERE d.draft AND d.updated_at < now() - $1::interval
		AND NOT EXISTS (SELECT 1 FROM lawyer_requests l WHERE l.document_id = d.id AND l.status <> 'closed')`, DraftTTL)
	if err != nil {
		return r, err
	}
	r.Drafts = tag.RowsAffected()
	tag, err = s.DB.Exec(ctx, `DELETE FROM ai_feedback WHERE created_at < now() - $1::interval`, FeedbackTTL)
	if err != nil {
		return r, err
	}
	r.Feedback = tag.RowsAffected()
	return r, nil
}

// prefixed qualifies a comma-separated column list with a table alias.
func prefixed(alias, cols string) string {
	parts := strings.Split(cols, ", ")
	for i, p := range parts {
		parts[i] = alias + p
	}
	return strings.Join(parts, ", ")
}
