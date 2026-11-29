package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/dogovor-ai/api/internal/auth"
)

// ErrConflict means the operation does not fit the current state.
var ErrConflict = errors.New("conflict")

// MFA is a user's second-factor enrolment.
type MFA struct {
	SecretEnc []byte
	EnabledAt *time.Time
	LastStep  int64
}

// MFAByUser returns the enrolment, ErrNotFound if there is none.
func (s *Store) MFAByUser(ctx context.Context, userID uuid.UUID) (MFA, error) {
	var m MFA
	err := s.DB.QueryRow(ctx, `SELECT secret_enc, enabled_at, last_step FROM user_mfa WHERE user_id = $1`, userID).
		Scan(&m.SecretEnc, &m.EnabledAt, &m.LastStep)
	return m, notFound(err)
}

// StartMFA stores a new pending secret, replacing an unconfirmed one.
// It refuses with ErrConflict once the second factor is enabled.
func (s *Store) StartMFA(ctx context.Context, userID uuid.UUID, secretEnc []byte) error {
	tag, err := s.DB.Exec(ctx, `INSERT INTO user_mfa (user_id, secret_enc) VALUES ($1, $2)
		ON CONFLICT (user_id) DO UPDATE SET secret_enc = EXCLUDED.secret_enc, last_step = 0, created_at = now()
		WHERE user_mfa.enabled_at IS NULL`, userID, secretEnc)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrConflict
	}
	return nil
}

// EnableMFA confirms a pending enrolment with the step of the code that
// proved it and stores the backup codes.
func (s *Store) EnableMFA(ctx context.Context, userID uuid.UUID, step int64, hashes [][]byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE user_mfa SET enabled_at = now(), last_step = $2
			WHERE user_id = $1 AND enabled_at IS NULL`, userID, step)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrConflict
		}
		return replaceCodes(ctx, tx, userID, hashes)
	})
}

// AdvanceMFAStep records a used time step; false if it is not newer than the
// last one (a replayed or concurrent code).
func (s *Store) AdvanceMFAStep(ctx context.Context, userID uuid.UUID, step int64) (bool, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE user_mfa SET last_step = $2
		WHERE user_id = $1 AND enabled_at IS NOT NULL AND last_step < $2`, userID, step)
	return tag.RowsAffected() == 1, err
}

// UseBackupCode spends a code; returns how many remain.
func (s *Store) UseBackupCode(ctx context.Context, userID uuid.UUID, hash []byte) (int, bool, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE user_mfa_backup_codes SET used_at = now()
		WHERE user_id = $1 AND code_hash = $2 AND used_at IS NULL`, userID, hash)
	if err != nil || tag.RowsAffected() == 0 {
		return 0, false, err
	}
	left, err := s.BackupCodesLeft(ctx, userID)
	return left, true, err
}

// ReplaceBackupCodes swaps all codes for a new set.
func (s *Store) ReplaceBackupCodes(ctx context.Context, userID uuid.UUID, hashes [][]byte) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error { return replaceCodes(ctx, tx, userID, hashes) })
}

func replaceCodes(ctx context.Context, tx pgx.Tx, userID uuid.UUID, hashes [][]byte) error {
	if _, err := tx.Exec(ctx, `DELETE FROM user_mfa_backup_codes WHERE user_id = $1`, userID); err != nil {
		return err
	}
	for _, h := range hashes {
		if _, err := tx.Exec(ctx, `INSERT INTO user_mfa_backup_codes (user_id, code_hash) VALUES ($1, $2)`, userID, h); err != nil {
			return err
		}
	}
	return nil
}

// BackupCodesLeft counts unused codes.
func (s *Store) BackupCodesLeft(ctx context.Context, userID uuid.UUID) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM user_mfa_backup_codes WHERE user_id = $1 AND used_at IS NULL`, userID).Scan(&n)
	return n, err
}

// ResetMFA removes the second factor and signs the user out everywhere, so
// they enrol again on their next visit to the admin area.
func (s *Store) ResetMFA(ctx context.Context, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for _, q := range []string{
			`DELETE FROM user_mfa_backup_codes WHERE user_id = $1`,
			`DELETE FROM user_mfa WHERE user_id = $1`,
			`DELETE FROM sessions WHERE user_id = $1`,
		} {
			if _, err := tx.Exec(ctx, q, userID); err != nil {
				return err
			}
		}
		return nil
	})
}

// DropMFA removes an enrolment and its backup codes but keeps sessions:
// used when the secret can no longer be decrypted (MFA_KEY changed).
func (s *Store) DropMFA(ctx context.Context, userID uuid.UUID) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM user_mfa_backup_codes WHERE user_id = $1`, userID); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM user_mfa WHERE user_id = $1`, userID)
		return err
	})
}

// ConfirmSessionMFA replaces the session with a fresh one marked as
// confirmed at `at` (app clock, the same clock that checks freshness).
// Rotating the token on a privilege change follows OWASP ASVS 3.2.1.
func (s *Store) ConfirmSessionMFA(ctx context.Context, oldHash []byte, userID uuid.UUID, at time.Time) (token, csrf string, err error) {
	token, csrf = auth.NewToken(), auth.NewToken()
	err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1 AND user_id = $2`, oldHash, userID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at, mfa_at) VALUES ($1, $2, $3, $4, $5)`,
			auth.HashToken(token), userID, csrf, time.Now().Add(SessionTTL), at)
		return err
	})
	return token, csrf, err
}
