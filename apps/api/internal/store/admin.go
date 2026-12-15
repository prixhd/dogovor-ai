package store

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Role is an account role.
type Role string

// Roles.
const (
	RoleUser   Role = "user"
	RoleEditor Role = "editor" // articles
	RoleLawyer Role = "lawyer" // templates and their review
	RoleAdmin  Role = "admin"  // everything
)

// ValidRole reports whether r is one of the known roles.
func ValidRole(r string) bool {
	switch Role(r) {
	case RoleUser, RoleEditor, RoleLawyer, RoleAdmin:
		return true
	}
	return false
}

// ErrBlocked is returned for blocked accounts.
var ErrBlocked = errors.New("blocked")

// UserRow is a user in the admin list.
type UserRow struct {
	User
	Documents int `json:"documents"`
	// MFA is true when the second factor is enabled.
	MFA bool `json:"mfa"`
}

// ListUsers searches users by email or name; returns a page and the total.
// Email and name are sealed, so the database cannot match a part of them:
// a non-empty search opens and filters them in Go. The ordinary list
// opens only the requested page.
func (s *Store) ListUsers(ctx context.Context, q string, limit, offset int) ([]UserRow, int, error) {
	limit = min(max(limit, 1), 100)
	offset = max(offset, 0)
	q = strings.ToLower(strings.TrimSpace(q))
	page, total, err := s.userPage(ctx, q, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	out := make([]UserRow, len(page))
	ids := make([]uuid.UUID, len(page))
	for i, u := range page {
		out[i] = UserRow{User: u}
		ids[i] = u.ID
	}
	if len(ids) == 0 {
		return out, total, nil
	}
	stats, err := s.DB.Query(ctx, `SELECT u.id,
		(SELECT count(*) FROM documents d WHERE d.owner_id = u.id),
		EXISTS (SELECT 1 FROM user_mfa m WHERE m.user_id = u.id AND m.enabled_at IS NOT NULL)
		FROM unnest($1::uuid[]) AS u(id)`, ids)
	if err != nil {
		return nil, 0, err
	}
	defer stats.Close()
	at := make(map[uuid.UUID]int, len(ids))
	for i, id := range ids {
		at[id] = i
	}
	for stats.Next() {
		var id uuid.UUID
		var docs int
		var mfa bool
		if err := stats.Scan(&id, &docs, &mfa); err != nil {
			return nil, 0, err
		}
		out[at[id]].Documents, out[at[id]].MFA = docs, mfa
	}
	return out, total, stats.Err()
}

func (s *Store) userPage(ctx context.Context, q string, limit, offset int) ([]User, int, error) {
	query := `SELECT ` + userCols + ` FROM users ORDER BY created_at DESC, id DESC`
	if q == "" {
		var total int
		if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM users`).Scan(&total); err != nil {
			return nil, 0, err
		}
		rows, err := s.DB.Query(ctx, query+" LIMIT $1 OFFSET $2", limit, offset)
		if err != nil {
			return nil, 0, err
		}
		page, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (User, error) { return s.scanUser(r) })
		return page, total, err
	}
	rows, err := s.DB.Query(ctx, query)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	page := make([]User, 0, limit)
	var total int
	for rows.Next() {
		u, err := s.scanUser(rows)
		if err != nil {
			return nil, 0, err
		}
		if strings.Contains(strings.ToLower(u.Email), q) || strings.Contains(strings.ToLower(u.Name), q) {
			if total >= offset && len(page) < limit {
				page = append(page, u)
			}
			total++
		}
	}
	return page, total, rows.Err()
}

// UserByID returns a user.
func (s *Store) UserByID(ctx context.Context, id uuid.UUID) (User, error) {
	return s.scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1`, id))
}

// SetRole changes a user's role.
// Confirmations of the second factor are cleared: a re-promoted user
// confirms again.
func (s *Store) SetRole(ctx context.Context, id uuid.UUID, role Role) (User, error) {
	u, err := s.scanUser(s.DB.QueryRow(ctx, `UPDATE users SET role = $2 WHERE id = $1 RETURNING `+userCols, id, role))
	if err == nil {
		err = s.clearMFAConfirmations(ctx, s.DB, u.ID)
	}
	return u, err
}

type execer interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

func (s *Store) clearMFAConfirmations(ctx context.Context, db execer, id uuid.UUID) error {
	_, err := db.Exec(ctx, `UPDATE sessions SET mfa_at = NULL WHERE user_id = $1`, id)
	return err
}

// SetBlocked blocks or unblocks a user; blocking ends all their sessions.
func (s *Store) SetBlocked(ctx context.Context, id uuid.UUID, blocked bool) (User, error) {
	u, err := s.scanUser(s.DB.QueryRow(ctx, `UPDATE users SET blocked_at = CASE WHEN $2 THEN COALESCE(blocked_at, now()) ELSE NULL END
		WHERE id = $1 RETURNING `+userCols, id, blocked))
	if err == nil && blocked {
		_, err = s.DB.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id)
	}
	return u, err
}

// StatTotals are overall counters for the admin overview.
type StatTotals struct {
	Users     int `json:"users"`
	Documents int `json:"documents"`
	Parties   int `json:"parties"`
	AIToday   int `json:"aiToday"`
}

// StatDay is one day of activity (UTC).
type StatDay struct {
	Day           string `json:"day"`
	Registrations int    `json:"registrations"`
	Documents     int    `json:"documents"`
	AIRequests    int    `json:"aiRequests"`
}

// Stats is the admin overview.
type Stats struct {
	Totals StatTotals `json:"totals"`
	Days   []StatDay  `json:"days"`
}

// Stats returns totals and per-day activity for the last `days` days
// including today; days without events are present with zeros.
func (s *Store) Stats(ctx context.Context, days int) (Stats, error) {
	var st Stats
	err := s.DB.QueryRow(ctx, `SELECT
		(SELECT count(*) FROM users), (SELECT count(*) FROM documents), (SELECT count(*) FROM parties),
		COALESCE((SELECT count FROM usage_counters WHERE subject = 'global' AND kind = 'ai' AND day = (now() AT TIME ZONE 'utc')::date), 0)`).
		Scan(&st.Totals.Users, &st.Totals.Documents, &st.Totals.Parties, &st.Totals.AIToday)
	if err != nil {
		return st, err
	}
	rows, err := s.DB.Query(ctx, `WITH d AS (
		SELECT generate_series((now() AT TIME ZONE 'utc')::date - ($1::int - 1), (now() AT TIME ZONE 'utc')::date, '1 day')::date AS day)
		SELECT to_char(d.day, 'YYYY-MM-DD'),
			(SELECT count(*) FROM users u WHERE (u.created_at AT TIME ZONE 'utc')::date = d.day),
			(SELECT count(*) FROM documents x WHERE (x.created_at AT TIME ZONE 'utc')::date = d.day),
			COALESCE((SELECT c.count FROM usage_counters c WHERE c.subject = 'global' AND c.kind = 'ai' AND c.day = d.day), 0)
		FROM d ORDER BY d.day`, days)
	if err != nil {
		return st, err
	}
	st.Days, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (StatDay, error) {
		var d StatDay
		err := r.Scan(&d.Day, &d.Registrations, &d.Documents, &d.AIRequests)
		return d, err
	})
	return st, err
}

// AuditEntry is one admin action.
type AuditEntry struct {
	ID         uuid.UUID `json:"id"`
	ActorEmail string    `json:"actorEmail"`
	Action     string    `json:"action"`
	Target     string    `json:"target"`
	// TargetEmail is the account the action was about (role, block, 2FA
	// reset), empty when the target is not a user.
	TargetEmail string         `json:"targetEmail"`
	Details     map[string]any `json:"details"`
	CreatedAt   time.Time      `json:"createdAt"`
}

// AddAudit records an admin action. actor may be uuid.Nil (console).
func (s *Store) AddAudit(ctx context.Context, actor uuid.UUID, action, target string, details map[string]any) error {
	var actorID any
	if actor != uuid.Nil {
		actorID = actor
	}
	if details == nil {
		details = map[string]any{}
	}
	_, err := s.DB.Exec(ctx, `INSERT INTO admin_audit (id, actor_id, action, target, details) VALUES ($1, $2, $3, $4, $5)`,
		newID(), actorID, action, target, details)
	return err
}

// ListAudit returns admin actions, newest first.
func (s *Store) ListAudit(ctx context.Context, limit, offset int) ([]AuditEntry, error) {
	limit = min(max(limit, 1), 200)
	// The target is a user id for account actions and a slug, date or file
	// name otherwise: CASE casts only real ids (a bare ::uuid would fail).
	rows, err := s.DB.Query(ctx, `SELECT a.id, u.id, u.email, u.email_enc, a.action, a.target, t.id, t.email, t.email_enc, a.details, a.created_at
		FROM admin_audit a LEFT JOIN users u ON u.id = a.actor_id
		LEFT JOIN users t ON t.id = CASE WHEN a.target ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN a.target::uuid END
		ORDER BY a.created_at DESC, a.id DESC LIMIT $1 OFFSET $2`, limit, max(offset, 0))
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AuditEntry, error) {
		var e AuditEntry
		var actor, target *uuid.UUID
		var actorEmail, targetEmail *string
		var actorEnc, targetEnc []byte
		if err := r.Scan(&e.ID, &actor, &actorEmail, &actorEnc, &e.Action, &e.Target, &target, &targetEmail, &targetEnc, &e.Details, &e.CreatedAt); err != nil {
			return e, err
		}
		var err error
		if e.ActorEmail, err = s.openEmail(actor, actorEmail, actorEnc); err != nil {
			return e, err
		}
		e.TargetEmail, err = s.openEmail(target, targetEmail, targetEnc)
		return e, err
	})
}

// SetRoleByEmail changes the role of the user with this email (console use).
func (s *Store) SetRoleByEmail(ctx context.Context, email string, role Role) (User, error) {
	h, err := s.emailHash(email)
	if err != nil {
		return User{}, err
	}
	u, err := s.scanUser(s.DB.QueryRow(ctx, `UPDATE users SET role = $3 WHERE `+byEmail+` RETURNING `+userCols, h, NormalizeEmail(email), role))
	if err == nil {
		err = s.clearMFAConfirmations(ctx, s.DB, u.ID)
	}
	return u, err
}

// AdminUpdateUser applies a role and/or block change and writes the audit
// entries in one transaction: either everything is saved, or nothing.
// The row is locked so concurrent changes record the correct "from".
func (s *Store) AdminUpdateUser(ctx context.Context, actor, id uuid.UUID, role *Role, blocked *bool) (User, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	cur, err := s.scanUser(tx.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE id = $1 FOR UPDATE`, id))
	if err != nil {
		return User{}, err
	}
	audit := func(action string, details map[string]any) error {
		if details == nil {
			details = map[string]any{}
		}
		_, err := tx.Exec(ctx, `INSERT INTO admin_audit (id, actor_id, action, target, details) VALUES ($1, $2, $3, $4, $5)`,
			newID(), actor, action, id.String(), details)
		return err
	}
	if role != nil && *role != cur.Role {
		from := cur.Role
		if cur, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET role = $2 WHERE id = $1 RETURNING `+userCols, id, *role)); err != nil {
			return User{}, err
		}
		if err := s.clearMFAConfirmations(ctx, tx, id); err != nil {
			return User{}, err
		}
		if err := audit("user.role", map[string]any{"from": string(from), "to": string(*role)}); err != nil {
			return User{}, err
		}
	}
	if blocked != nil && *blocked != (cur.BlockedAt != nil) {
		if cur, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET blocked_at = CASE WHEN $2 THEN now() ELSE NULL END
			WHERE id = $1 RETURNING `+userCols, id, *blocked)); err != nil {
			return User{}, err
		}
		action := "user.unblock"
		if *blocked {
			action = "user.block"
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, id); err != nil {
				return User{}, err
			}
		}
		if err := audit(action, nil); err != nil {
			return User{}, err
		}
	}
	return cur, tx.Commit(ctx)
}
