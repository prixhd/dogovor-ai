// Package store contains all Postgres queries. Every query on user-owned
// rows filters by owner_id, so other users' rows look like "not found".
package store

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/dogovor-ai/api/internal/auth"
)

// Errors returned by the store.
var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email taken")
)

// Store wraps the connection pool.
type Store struct{ DB *pgxpool.Pool }

// New creates a Store.
func New(db *pgxpool.Pool) *Store { return &Store{DB: db} }

func newID() uuid.UUID { return uuid.Must(uuid.NewV7()) }

func notFound(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// ---------- users ----------

// User is an account.
type User struct {
	ID           uuid.UUID  `json:"id"`
	Email        string     `json:"email"`
	Name         string     `json:"name"`
	PasswordHash *string    `json:"-"`
	Role         Role       `json:"role"`
	BlockedAt    *time.Time `json:"blockedAt,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
}

const userCols = "id, email, name, password_hash, role, blocked_at, created_at"

func scanUser(r pgx.Row) (User, error) {
	var u User
	err := r.Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.Role, &u.BlockedAt, &u.CreatedAt)
	return u, notFound(err)
}

// NormalizeEmail lowercases and trims an address.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// CreateUser inserts a password user.
func (s *Store) CreateUser(ctx context.Context, email, name, hash string) (User, error) {
	u, err := scanUser(s.DB.QueryRow(ctx,
		`INSERT INTO users (id, email, name, password_hash) VALUES ($1, $2, $3, $4) RETURNING `+userCols,
		newID(), NormalizeEmail(email), strings.TrimSpace(name), hash))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, ErrEmailTaken
	}
	return u, err
}

// UserByEmail finds a user by email.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	return scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE email = $1`, NormalizeEmail(email)))
}

// UpsertYandexUser links or creates an account for a Yandex ID login.
func (s *Store) UpsertYandexUser(ctx context.Context, yandexID, email, name string) (User, error) {
	email = NormalizeEmail(email)
	if u, err := scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE yandex_id = $1`, yandexID)); err == nil {
		return u, nil
	}
	// Link to an existing email account (Yandex verifies email ownership).
	if email != "" {
		u, err := scanUser(s.DB.QueryRow(ctx,
			`UPDATE users SET yandex_id = $1 WHERE email = $2 AND yandex_id IS NULL RETURNING `+userCols, yandexID, email))
		if err == nil {
			return u, nil
		}
	}
	if email == "" {
		email = "yandex-" + yandexID + "@users.dogovor.ai"
	}
	return scanUser(s.DB.QueryRow(ctx,
		`INSERT INTO users (id, email, name, yandex_id) VALUES ($1, $2, $3, $4) RETURNING `+userCols,
		newID(), email, name, yandexID))
}

// ---------- sessions ----------

// SessionTTL is how long a session lives.
const SessionTTL = 30 * 24 * time.Hour

// Session describes an authenticated browser session.
type Session struct {
	User User
	CSRF string
	// TokenHash identifies the session row.
	TokenHash []byte
	// MFAAt is when the second factor was confirmed in this session.
	MFAAt *time.Time
	// MFAEnrolled is true when the user has an enabled second factor.
	MFAEnrolled bool
}

// CreateSession issues a new session and returns the raw token and CSRF token.
func (s *Store) CreateSession(ctx context.Context, userID uuid.UUID) (token, csrf string, err error) {
	token, csrf = auth.NewToken(), auth.NewToken()
	_, err = s.DB.Exec(ctx, `INSERT INTO sessions (token_hash, user_id, csrf_token, expires_at) VALUES ($1, $2, $3, $4)`,
		auth.HashToken(token), userID, csrf, time.Now().Add(SessionTTL))
	return token, csrf, err
}

// SessionByToken resolves a raw token to its user.
func (s *Store) SessionByToken(ctx context.Context, token string) (Session, error) {
	var sess Session
	err := s.DB.QueryRow(ctx, `SELECT u.id, u.email, u.name, u.password_hash, u.role, u.blocked_at, u.created_at, s.csrf_token, s.token_hash, s.mfa_at,
		EXISTS (SELECT 1 FROM user_mfa m WHERE m.user_id = u.id AND m.enabled_at IS NOT NULL)
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.blocked_at IS NULL`, auth.HashToken(token)).
		Scan(&sess.User.ID, &sess.User.Email, &sess.User.Name, &sess.User.PasswordHash, &sess.User.Role, &sess.User.BlockedAt, &sess.User.CreatedAt, &sess.CSRF, &sess.TokenHash, &sess.MFAAt, &sess.MFAEnrolled)
	return sess, notFound(err)
}

// DeleteSession logs a session out.
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM sessions WHERE token_hash = $1`, auth.HashToken(token))
	return err
}

// ---------- documents ----------

// Document is a saved, user-owned filled template.
type Document struct {
	ID              uuid.UUID       `json:"id"`
	TemplateSlug    string          `json:"templateSlug"`
	TemplateVersion int             `json:"templateVersion"`
	Title           string          `json:"title"`
	Data            json.RawMessage `json:"data"`
	Edits           json.RawMessage `json:"edits"`
	// Body holds the blocks of an AI-drafted document (no template).
	Body json.RawMessage `json:"body,omitempty"`
	// CheckFindings and CheckDecisions belong to a contract check.
	CheckFindings  json.RawMessage `json:"checkFindings,omitempty"`
	CheckDecisions json.RawMessage `json:"checkDecisions,omitempty"`
	CreatedAt      time.Time       `json:"createdAt"`
	UpdatedAt      time.Time       `json:"updatedAt"`
}

const docCols = "id, template_slug, template_version, title, data, edits, body, check_findings, check_decisions, created_at, updated_at"

func scanDoc(r pgx.Row) (Document, error) {
	var d Document
	err := r.Scan(&d.ID, &d.TemplateSlug, &d.TemplateVersion, &d.Title, &d.Data, &d.Edits, &d.Body, &d.CheckFindings, &d.CheckDecisions, &d.CreatedAt, &d.UpdatedAt)
	return d, notFound(err)
}

// CreateDocument stores a new document.
func (s *Store) CreateDocument(ctx context.Context, owner uuid.UUID, slug string, version int, title string, data, edits json.RawMessage) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, data, edits)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING `+docCols, newID(), owner, slug, version, title, data, edits))
}

// CreateAIDocument stores a document drafted by AI: no template, only blocks.
func (s *Store) CreateAIDocument(ctx context.Context, owner uuid.UUID, title string, body json.RawMessage) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, body)
		VALUES ($1, $2, '', 0, $3, $4) RETURNING `+docCols, newID(), owner, title, body))
}

// CreateCheckDocument stores a checked contract: paragraphs and found risks.
func (s *Store) CreateCheckDocument(ctx context.Context, owner uuid.UUID, title string, body, findings json.RawMessage) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, body, check_findings, check_decisions)
		VALUES ($1, $2, '', 0, $3, $4, $5, '{}') RETURNING `+docCols, newID(), owner, title, body, findings))
}

// SetCheckDecisions saves the user's decisions on the risks of a check and
// the matching edits of the contract in one statement, so they never diverge.
func (s *Store) SetCheckDecisions(ctx context.Context, owner, id uuid.UUID, decisions, edits json.RawMessage) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `UPDATE documents SET check_decisions = $3, edits = $4, updated_at = now()
		WHERE id = $1 AND owner_id = $2 AND check_findings IS NOT NULL RETURNING `+docCols, id, owner, decisions, edits))
}

// GetDocument returns a document owned by owner.
func (s *Store) GetDocument(ctx context.Context, owner, id uuid.UUID) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `SELECT `+docCols+` FROM documents WHERE id = $1 AND owner_id = $2`, id, owner))
}

// UpdateDocument patches non-nil fields.
func (s *Store) UpdateDocument(ctx context.Context, owner, id uuid.UUID, title *string, data, edits json.RawMessage) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `UPDATE documents SET
		title = COALESCE($3, title), data = COALESCE($4, data), edits = COALESCE($5, edits), updated_at = now()
		WHERE id = $1 AND owner_id = $2 RETURNING `+docCols, id, owner, title, nullJSON(data), nullJSON(edits)))
}

// ListDocuments returns the owner's documents, newest first.
func (s *Store) ListDocuments(ctx context.Context, owner uuid.UUID) ([]Document, error) {
	// The list needs neither the blocks nor the risks: only whether it is a check.
	cols := strings.NewReplacer("body", "NULL::jsonb", "check_findings", "CASE WHEN check_findings IS NULL THEN NULL ELSE '[]'::jsonb END", "check_decisions", "NULL::jsonb").Replace(docCols)
	rows, err := s.DB.Query(ctx, `SELECT `+cols+` FROM documents WHERE owner_id = $1 ORDER BY updated_at DESC LIMIT 500`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Document, error) { return scanDoc(r) })
}

// DuplicateDocument copies a document of the same owner.
func (s *Store) DuplicateDocument(ctx context.Context, owner, id uuid.UUID) (Document, error) {
	return scanDoc(s.DB.QueryRow(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, data, edits, body, check_findings, check_decisions)
		SELECT $3, owner_id, template_slug, template_version, title || ' (копия)', data, edits, body, check_findings, check_decisions FROM documents
		WHERE id = $1 AND owner_id = $2 RETURNING `+docCols, id, owner, newID()))
}

// DeleteDocument removes a document of the owner.
func (s *Store) DeleteDocument(ctx context.Context, owner, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM documents WHERE id = $1 AND owner_id = $2`, id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

func nullJSON(b json.RawMessage) any {
	if len(b) == 0 {
		return nil
	}
	return []byte(b)
}

// ---------- parties (cards) ----------

// Party is a saved set of requisites for a person, IP or organisation.
type Party struct {
	ID        uuid.UUID         `json:"id"`
	Kind      string            `json:"kind"`
	Title     string            `json:"title"`
	Data      map[string]string `json:"data"`
	CreatedAt time.Time         `json:"createdAt"`
	UpdatedAt time.Time         `json:"updatedAt"`
}

const partyCols = "id, kind, title, data, created_at, updated_at"

func scanParty(r pgx.Row) (Party, error) {
	var p Party
	err := r.Scan(&p.ID, &p.Kind, &p.Title, &p.Data, &p.CreatedAt, &p.UpdatedAt)
	return p, notFound(err)
}

// CreateParty stores a card.
func (s *Store) CreateParty(ctx context.Context, owner uuid.UUID, kind, title string, data map[string]string) (Party, error) {
	return scanParty(s.DB.QueryRow(ctx, `INSERT INTO parties (id, owner_id, kind, title, data) VALUES ($1, $2, $3, $4, $5) RETURNING `+partyCols,
		newID(), owner, kind, title, data))
}

// GetParty returns a card of the owner.
func (s *Store) GetParty(ctx context.Context, owner, id uuid.UUID) (Party, error) {
	return scanParty(s.DB.QueryRow(ctx, `SELECT `+partyCols+` FROM parties WHERE id = $1 AND owner_id = $2`, id, owner))
}

// UpdateParty replaces a card's fields.
func (s *Store) UpdateParty(ctx context.Context, owner, id uuid.UUID, kind, title string, data map[string]string) (Party, error) {
	return scanParty(s.DB.QueryRow(ctx, `UPDATE parties SET kind = $3, title = $4, data = $5, updated_at = now()
		WHERE id = $1 AND owner_id = $2 RETURNING `+partyCols, id, owner, kind, title, data))
}

// ListParties returns the owner's cards.
func (s *Store) ListParties(ctx context.Context, owner uuid.UUID) ([]Party, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+partyCols+` FROM parties WHERE owner_id = $1 ORDER BY updated_at DESC LIMIT 500`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Party, error) { return scanParty(r) })
}

// DeleteParty removes a card.
func (s *Store) DeleteParty(ctx context.Context, owner, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM parties WHERE id = $1 AND owner_id = $2`, id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- usage & rate limits ----------

// TakeDaily atomically increments today's (UTC) counter if it is below
// limit. It returns the new count and false when the limit is reached.
func (s *Store) TakeDaily(ctx context.Context, subject, kind string, limit int) (int, bool, error) {
	return s.TakeDailyN(ctx, subject, kind, limit, 1)
}

// TakeDailyN atomically adds n to today's counter if it stays within limit.
func (s *Store) TakeDailyN(ctx context.Context, subject, kind string, limit, n int) (int, bool, error) {
	var c int
	err := s.DB.QueryRow(ctx, `INSERT INTO usage_counters (subject, kind, day, count)
		SELECT $1, $2, (now() AT TIME ZONE 'utc')::date, $4::int WHERE $4::int <= $3::int
		ON CONFLICT (subject, kind, day) DO UPDATE SET count = usage_counters.count + $4::int
		WHERE usage_counters.count + $4::int <= $3::int RETURNING count`, subject, kind, limit, n).Scan(&c)
	if errors.Is(err, pgx.ErrNoRows) {
		return limit, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	return c, true, nil
}

// RefundDaily gives back one unit (e.g. the AI provider failed).
func (s *Store) RefundDaily(ctx context.Context, subject, kind string) error {
	return s.RefundDailyN(ctx, subject, kind, 1)
}

// RefundDailyN gives back n units taken today.
func (s *Store) RefundDailyN(ctx context.Context, subject, kind string, n int) error {
	_, err := s.DB.Exec(ctx, `UPDATE usage_counters SET count = GREATEST(count - $3::int, 0)
		WHERE subject = $1 AND kind = $2 AND day = (now() AT TIME ZONE 'utc')::date`, subject, kind, n)
	return err
}

// UsedDaily returns today's counter value.
func (s *Store) UsedDaily(ctx context.Context, subject, kind string) (int, error) {
	var n int
	err := s.DB.QueryRow(ctx, `SELECT count FROM usage_counters WHERE subject = $1 AND kind = $2 AND day = (now() AT TIME ZONE 'utc')::date`,
		subject, kind).Scan(&n)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return n, err
}

// now is the clock of rate limits; tests replace it.
var now = time.Now

// rateKeep is how long rate buckets are kept: longer than the longest window.
const rateKeep = 24 * 60 * 60

// Hit counts a request in a fixed window and reports whether it is within
// the limit. A bucket is the window's start in Unix seconds, so buckets of
// different window sizes share one scale and the cleanup (rows older than a
// day) never touches the current window of a longer limit.
func (s *Store) Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, error) {
	w := int64(window.Seconds())
	start := now().Unix() / w * w
	var n int
	err := s.DB.QueryRow(ctx, `INSERT INTO rate_buckets (key, bucket, count) VALUES ($1, $2, 1)
		ON CONFLICT (key, bucket) DO UPDATE SET count = rate_buckets.count + 1 RETURNING count`, key, start).Scan(&n)
	if err != nil {
		return false, err
	}
	if n == 1 && (start/w)%50 == 0 {
		// Opportunistic cleanup of buckets older than any window.
		_, _ = s.DB.Exec(ctx, `DELETE FROM rate_buckets WHERE bucket < $1`, start-rateKeep)
	}
	return n <= limit, nil
}
