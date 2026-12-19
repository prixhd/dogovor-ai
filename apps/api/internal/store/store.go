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
	"github.com/dogovor-ai/api/internal/seal"
)

// Errors returned by the store.
var (
	ErrNotFound   = errors.New("not found")
	ErrEmailTaken = errors.New("email taken")
)

// Store wraps the connection pool and the cipher for user data.
type Store struct {
	DB     *pgxpool.Pool
	cipher *seal.Box
	// emailKey keys the email lookup hash (users_crypt.go).
	emailKey []byte
}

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
	// EmailVerifiedAt is when the address was confirmed (nil: not yet).
	EmailVerifiedAt *time.Time `json:"emailVerifiedAt,omitempty"`
}

// NormalizeEmail lowercases and trims an address.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// CreateUser inserts a password user.
func (s *Store) CreateUser(ctx context.Context, email, name, hash string) (User, error) {
	id := newID()
	sealed, err := s.sealUser(id, email, strings.TrimSpace(name))
	if err != nil {
		return User{}, err
	}
	u, err := s.scanUser(s.DB.QueryRow(ctx,
		`INSERT INTO users (id, email_hash, email_enc, name_enc, password_hash, terms_accepted_at) VALUES ($1, $2, $3, $4, $5, now()) RETURNING `+userCols,
		id, sealed.hash, sealed.email, sealed.name, hash))
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return User{}, ErrEmailTaken
	}
	return u, err
}

// UserByEmail finds a user by email.
func (s *Store) UserByEmail(ctx context.Context, email string) (User, error) {
	h, err := s.emailHash(email)
	if err != nil {
		return User{}, err
	}
	return s.scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE `+byEmail, h, NormalizeEmail(email)))
}

// Yandex sign-in outcomes the caller reports to the owner and the audit log.
const (
	YandexExisting = ""         // the Yandex ID was already linked
	YandexCreated  = "created"  // a new account
	YandexLinked   = "linked"   // linked to a confirmed account with the same address
	YandexTakeover = "takeover" // an unconfirmed account with the address: password and sessions dropped
)

// PlaceholderEmail is the address of a Yandex account that has none; the
// reserved .invalid zone guarantees no mail ever goes there.
func PlaceholderEmail(yandexID string) string { return "yandex-" + yandexID + "@users.invalid" }

// UpsertYandexUser links or creates an account for a Yandex ID login and
// says what happened.
func (s *Store) UpsertYandexUser(ctx context.Context, yandexID, email, name string) (User, string, error) {
	email = NormalizeEmail(email)
	if u, err := s.scanUser(s.DB.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE yandex_id = $1`, yandexID)); err == nil {
		return u, YandexExisting, nil
	}
	if email != "" {
		h, err := s.emailHash(email)
		if err != nil {
			return User{}, "", err
		}
		var u User
		event := YandexLinked
		err = pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
			cur, err := s.scanUser(tx.QueryRow(ctx, `SELECT `+userCols+` FROM users WHERE `+byEmail+` AND yandex_id IS NULL FOR UPDATE`, h, email))
			if err != nil {
				return err
			}
			if cur.EmailVerifiedAt != nil {
				// A confirmed account: Yandex proves the same owner.
				u, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET yandex_id = $2 WHERE id = $1 RETURNING `+userCols, cur.ID, yandexID))
				return err
			}
			// Someone registered this address without confirming it. The real
			// owner (proved by Yandex) takes the account over: the unknown
			// password and every session of that registration stop working.
			event = YandexTakeover
			if u, err = s.scanUser(tx.QueryRow(ctx, `UPDATE users SET yandex_id = $2, password_hash = NULL, email_verified_at = now()
				WHERE id = $1 RETURNING `+userCols, cur.ID, yandexID)); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `DELETE FROM sessions WHERE user_id = $1`, cur.ID); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `UPDATE email_tokens SET used_at = now() WHERE user_id = $1 AND used_at IS NULL`, cur.ID)
			return err
		})
		if err == nil {
			return u, event, nil
		}
		if !errors.Is(err, ErrNotFound) {
			return User{}, "", err
		}
	}
	if email == "" {
		email = PlaceholderEmail(yandexID)
	}
	id := newID()
	sealed, err := s.sealUser(id, email, name)
	if err != nil {
		return User{}, "", err
	}
	u, err := s.scanUser(s.DB.QueryRow(ctx,
		`INSERT INTO users (id, email_hash, email_enc, name_enc, yandex_id, email_verified_at, terms_accepted_at) VALUES ($1, $2, $3, $4, $5, now(), now()) RETURNING `+userCols,
		id, sealed.hash, sealed.email, sealed.name, yandexID))
	return u, YandexCreated, err
}

// ---------- sessions ----------

// SessionTTL is how long a session lives.
const SessionTTL = 30 * 24 * time.Hour

// Staff sessions are shorter (audit 09.12): a stolen staff session opens
// other people's data. They end 12 hours after sign-in or after 2 hours
// without requests, whichever comes first.
const (
	StaffSessionTTL  = 12 * time.Hour
	StaffSessionIdle = 2 * time.Hour
)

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
	// CreatedAt is when the session started (a fresh sign-in).
	CreatedAt time.Time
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
	var email *string
	var emailEnc, nameEnc []byte
	err := s.DB.QueryRow(ctx, `SELECT u.id, u.email, u.name, u.password_hash, u.role, u.blocked_at, u.created_at, u.email_verified_at, u.email_enc, u.name_enc, s.csrf_token, s.token_hash, s.mfa_at,
		EXISTS (SELECT 1 FROM user_mfa m WHERE m.user_id = u.id AND m.enabled_at IS NOT NULL), s.created_at
		FROM sessions s JOIN users u ON u.id = s.user_id
		WHERE s.token_hash = $1 AND s.expires_at > now() AND u.blocked_at IS NULL
		  AND (u.role = 'user' OR (s.created_at > now() - make_interval(secs => $2) AND s.last_seen_at > now() - make_interval(secs => $3)))`,
		auth.HashToken(token), StaffSessionTTL.Seconds(), StaffSessionIdle.Seconds()).
		Scan(&sess.User.ID, &email, &sess.User.Name, &sess.User.PasswordHash, &sess.User.Role, &sess.User.BlockedAt, &sess.User.CreatedAt, &sess.User.EmailVerifiedAt, &emailEnc, &nameEnc, &sess.CSRF, &sess.TokenHash, &sess.MFAAt, &sess.MFAEnrolled, &sess.CreatedAt)
	if err != nil {
		return sess, notFound(err)
	}
	if err := s.openUser(&sess.User, email, emailEnc, nameEnc); err != nil {
		return sess, err
	}
	// Activity for the idle limit, written at most once a minute per session.
	if _, err := s.DB.Exec(ctx, `UPDATE sessions SET last_seen_at = now() WHERE token_hash = $1 AND last_seen_at < now() - interval '1 minute'`, sess.TokenHash); err != nil {
		return sess, err
	}
	return sess, nil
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
	// Draft marks a questionnaire autosaved while it is filled; «Сохранить»
	// or a download clears it.
	Draft     bool `json:"draft"`
	Permanent bool `json:"permanent"`
}

// Document content and card requisites are stored encrypted (see crypt.go):
// the *_enc columns hold AES-GCM ciphertexts bound to the owner, column and
// row. Rows written before encryption (data_enc IS NULL) are read from the
// old plain columns until EncryptLegacy or the next write moves them.
const docCols = "id, owner_id, template_slug, template_version, title, data_enc, edits_enc, body_enc, findings_enc, decisions_enc, created_at, updated_at, data, edits, body, check_findings, check_decisions, title_enc, draft, permanent"

func (s *Store) scanDoc(r pgx.Row) (Document, error) {
	var d Document
	var owner uuid.UUID
	var data, edits, body, findings, decisions []byte
	var pData, pEdits, pBody, pFindings, pDecisions, encTitle []byte
	if err := r.Scan(&d.ID, &owner, &d.TemplateSlug, &d.TemplateVersion, &d.Title, &data, &edits, &body, &findings, &decisions, &d.CreatedAt, &d.UpdatedAt,
		&pData, &pEdits, &pBody, &pFindings, &pDecisions, &encTitle, &d.Draft, &d.Permanent); err != nil {
		return d, notFound(err)
	}
	var terr error
	if d.Title, terr = s.openString(rowKey{owner, d.ID}, colDocTitle, encTitle, d.Title); terr != nil {
		return d, terr
	}
	if data == nil { // not yet encrypted
		d.Data, d.Edits = orEmpty(pData), orEmpty(pEdits)
		d.Body, d.CheckFindings, d.CheckDecisions = nilIfEmpty(pBody), nilIfEmpty(pFindings), nilIfEmpty(pDecisions)
		return d, nil
	}
	k := rowKey{owner, d.ID}
	var err error
	if d.Data, err = s.openJSON(k, colDocData, data, "{}"); err != nil {
		return d, err
	}
	if d.Edits, err = s.openJSON(k, colDocEdits, edits, "{}"); err != nil {
		return d, err
	}
	if d.Body, err = s.openJSON(k, colDocBody, body, ""); err != nil {
		return d, err
	}
	if d.CheckFindings, err = s.openJSON(k, colDocFindings, findings, ""); err != nil {
		return d, err
	}
	d.CheckDecisions, err = s.openJSON(k, colDocDecisions, decisions, "")
	return d, err
}

func nilIfEmpty(b []byte) json.RawMessage {
	if len(b) == 0 {
		return nil
	}
	return b
}

// sealDoc encrypts the content columns of a document row; nil stays nil
// (SQL NULL), data and edits default to {}.
func (s *Store) sealDoc(k rowKey, data, edits, body, findings, decisions json.RawMessage) (encData, encEdits, encBody, encFindings, encDecisions []byte, err error) {
	if encData, err = s.sealJSON(k, colDocData, orEmpty(data)); err != nil {
		return
	}
	if encEdits, err = s.sealJSON(k, colDocEdits, orEmpty(edits)); err != nil {
		return
	}
	if encBody, err = s.sealJSON(k, colDocBody, body); err != nil {
		return
	}
	if encFindings, err = s.sealJSON(k, colDocFindings, findings); err != nil {
		return
	}
	encDecisions, err = s.sealJSON(k, colDocDecisions, decisions)
	return
}

func orEmpty(b []byte) json.RawMessage {
	if len(b) == 0 {
		return json.RawMessage("{}")
	}
	return b
}

func (s *Store) insertDoc(ctx context.Context, owner uuid.UUID, slug string, version int, title string, draft bool, data, edits, body, findings, decisions json.RawMessage, pilot ...pilotDocument) (Document, error) {
	id := newID()
	d, e, b, f, dec, err := s.sealDoc(rowKey{owner, id}, data, edits, body, findings, decisions)
	if err != nil {
		return Document{}, err
	}
	encTitle, err := s.sealString(rowKey{owner, id}, colDocTitle, title)
	if err != nil {
		return Document{}, err
	}
	var measure pilotDocument
	if len(pilot) > 0 {
		measure = pilot[0]
	}
	return s.scanDoc(s.DB.QueryRow(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, title_enc, data_enc, edits_enc, body_enc, findings_enc, decisions_enc, draft, pilot_source, pilot_ready_at)
		VALUES ($1, $2, $3, $4, '', $5, $6, $7, $8, $9, $10, $11, nullif($12, ''), CASE WHEN $13 THEN now() END) RETURNING `+docCols, id, owner, slug, version, encTitle, d, e, b, f, dec, draft, measure.source, measure.ready))
}

// CreateDocument stores a new document.
func (s *Store) CreateDocument(ctx context.Context, owner uuid.UUID, slug string, version int, title string, data, edits json.RawMessage) (Document, error) {
	return s.insertDoc(ctx, owner, slug, version, title, false, data, edits, nil, nil, nil)
}

// CreateDraftDocument stores a questionnaire autosaved while it is filled.
func (s *Store) CreateDraftDocument(ctx context.Context, owner uuid.UUID, slug string, version int, title string, data, edits json.RawMessage) (Document, error) {
	return s.insertDoc(ctx, owner, slug, version, title, true, data, edits, nil, nil, nil)
}

// CreatePilotQuestionnaire starts the cohort at the first saved questionnaire.
func (s *Store) CreatePilotQuestionnaire(ctx context.Context, owner uuid.UUID, slug string, version int, title string, data, edits json.RawMessage, draft, ready, fromAI bool) (Document, error) {
	source := PilotTemplate
	if fromAI {
		source = PilotAISuggestion
	}
	return s.insertDoc(ctx, owner, slug, version, title, draft, data, edits, nil, nil, nil, pilotDocument{source, ready})
}

// CreateAIDocument stores a document drafted by AI: no template, only blocks.
func (s *Store) CreateAIDocument(ctx context.Context, owner uuid.UUID, title string, body json.RawMessage) (Document, error) {
	return s.insertDoc(ctx, owner, "", 0, title, false, nil, nil, body, nil, nil, pilotDocument{PilotAIDraft, true})
}

// CreateCheckDocument stores a checked contract: paragraphs and found risks.
func (s *Store) CreateCheckDocument(ctx context.Context, owner uuid.UUID, title string, body, findings json.RawMessage) (Document, error) {
	return s.insertDoc(ctx, owner, "", 0, title, false, nil, nil, body, findings, json.RawMessage("{}"))
}

// SetCheckDecisions saves the user's decisions on the risks of a check and
// the matching edits of the contract in one statement, so they never diverge.
func (s *Store) SetCheckDecisions(ctx context.Context, owner, id uuid.UUID, decisions, edits json.RawMessage, expected ...time.Time) (Document, error) {
	if err := s.encryptLegacyDocument(ctx, owner, id); err != nil {
		return Document{}, err
	}
	k := rowKey{owner, id}
	dec, err := s.sealJSON(k, colDocDecisions, decisions)
	if err != nil {
		return Document{}, err
	}
	e, err := s.sealJSON(k, colDocEdits, orEmpty(edits))
	if err != nil {
		return Document{}, err
	}
	return s.scanDoc(s.DB.QueryRow(ctx, `UPDATE documents SET decisions_enc = $3, edits_enc = $4,
		updated_at = greatest(clock_timestamp(), updated_at + interval '1 microsecond')
		WHERE id = $1 AND owner_id = $2 AND findings_enc IS NOT NULL
		AND ($5::timestamptz IS NULL OR updated_at = $5) RETURNING `+docCols, id, owner, dec, e, expectedDocumentTime(expected)))
}

// GetDocument returns a document owned by owner.
func (s *Store) GetDocument(ctx context.Context, owner, id uuid.UUID) (Document, error) {
	return s.scanDoc(s.DB.QueryRow(ctx, `SELECT `+docCols+` FROM documents WHERE id = $1 AND owner_id = $2`, id, owner))
}

// UpdateDocument patches non-nil fields.
func (s *Store) UpdateDocument(ctx context.Context, owner, id uuid.UUID, title *string, data, edits json.RawMessage) (Document, error) {
	return s.PatchDocument(ctx, owner, id, title, data, edits, nil)
}

// PatchDocument patches non-nil fields, the draft mark included.
func (s *Store) PatchDocument(ctx context.Context, owner, id uuid.UUID, title *string, data, edits json.RawMessage, draft *bool, expected ...time.Time) (Document, error) {
	return s.patchDocument(ctx, owner, id, title, data, edits, draft, expectedDocumentTime(expected), false)
}

// PatchPilotQuestionnaire saves data and its first complete, valid explicit save together.
func (s *Store) PatchPilotQuestionnaire(ctx context.Context, owner, id uuid.UUID, title *string, data, edits json.RawMessage, draft *bool, expected time.Time, ready bool) (Document, error) {
	return s.patchDocument(ctx, owner, id, title, data, edits, draft, &expected, ready)
}

func (s *Store) patchDocument(ctx context.Context, owner, id uuid.UUID, title *string, data, edits json.RawMessage, draft *bool, expected *time.Time, ready bool) (Document, error) {
	if err := s.encryptLegacyDocument(ctx, owner, id); err != nil {
		return Document{}, err
	}
	k := rowKey{owner, id}
	d, err := s.sealJSON(k, colDocData, data)
	if err != nil {
		return Document{}, err
	}
	e, err := s.sealJSON(k, colDocEdits, edits)
	if err != nil {
		return Document{}, err
	}
	// A nil title keeps title_enc as it is (encryptLegacyDocument above has
	// already emptied a plain title).
	var t []byte
	if title != nil {
		if t, err = s.sealString(k, colDocTitle, *title); err != nil {
			return Document{}, err
		}
	}
	return s.scanDoc(s.DB.QueryRow(ctx, `UPDATE documents SET
		title_enc = COALESCE($3, title_enc), title = CASE WHEN $3::bytea IS NULL THEN title ELSE '' END,
		data_enc = COALESCE($4, data_enc), edits_enc = COALESCE($5, edits_enc), draft = COALESCE($6, draft),
        pilot_ready_at = CASE WHEN $8 AND pilot_source IN ('template', 'ai_suggestion') THEN COALESCE(pilot_ready_at, clock_timestamp()) ELSE pilot_ready_at END,
		updated_at = greatest(clock_timestamp(), updated_at + interval '1 microsecond')
		WHERE id = $1 AND owner_id = $2
		AND ($7::timestamptz IS NULL OR updated_at = $7) RETURNING `+docCols, id, owner, t, d, e, draft, expected, ready))
}

func expectedDocumentTime(expected []time.Time) *time.Time {
	if len(expected) == 0 {
		return nil
	}
	return &expected[0]
}

const documentListCols = `id, template_slug, template_version, title, title_enc,
 findings_enc IS NOT NULL OR check_findings IS NOT NULL, created_at, updated_at, draft, permanent`

func (s *Store) scanDocumentSummary(row pgx.Row, owner uuid.UUID) (Document, error) {
	var d Document
	var isCheck bool
	var encTitle []byte
	if err := row.Scan(&d.ID, &d.TemplateSlug, &d.TemplateVersion, &d.Title, &encTitle, &isCheck, &d.CreatedAt, &d.UpdatedAt, &d.Draft, &d.Permanent); err != nil {
		return d, err
	}
	var err error
	d.Title, err = s.openString(rowKey{owner, d.ID}, colDocTitle, encTitle, d.Title)
	if isCheck {
		d.CheckFindings = json.RawMessage("[]")
	}
	return d, err
}

// ListDocuments retains the original bounded response for existing clients.
func (s *Store) ListDocuments(ctx context.Context, owner uuid.UUID) ([]Document, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+documentListCols+` FROM documents WHERE owner_id = $1 ORDER BY updated_at DESC, id DESC LIMIT 500`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Document, error) { return s.scanDocumentSummary(r, owner) })
}

// PageDocuments decrypts only one page for the ordinary list. Search streams
// encrypted titles in Go and retains only one page of matches. The matcher
// must not query the database while the rows are open.
func (s *Store) PageDocuments(ctx context.Context, owner uuid.UUID, limit, offset int, ascending bool, match func(Document) bool) ([]Document, int, error) {
	limit = min(100, max(1, limit))
	offset = max(0, offset)
	query := `SELECT ` + documentListCols + ` FROM documents WHERE owner_id = $1 ORDER BY updated_at DESC, id DESC`
	if ascending {
		query = `SELECT ` + documentListCols + ` FROM documents WHERE owner_id = $1 ORDER BY updated_at, id`
	}
	args := []any{owner}
	out := make([]Document, 0, limit)
	var total int
	if match == nil {
		if err := s.DB.QueryRow(ctx, `SELECT count(*) FROM documents WHERE owner_id = $1`, owner).Scan(&total); err != nil {
			return nil, 0, err
		}
		query += " LIMIT $2 OFFSET $3"
		args = append(args, limit, offset)
	}
	rows, err := s.DB.Query(ctx, query, args...)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()
	for rows.Next() {
		d, err := s.scanDocumentSummary(rows, owner)
		if err != nil {
			return nil, 0, err
		}
		if match == nil {
			out = append(out, d)
		} else if match(d) {
			if total >= offset && len(out) < limit {
				out = append(out, d)
			}
			total++
		}
	}
	return out, total, rows.Err()
}

type DocumentTemplateRef struct {
	Slug    string
	Version int
}

func (s *Store) DocumentTemplateRefs(ctx context.Context, owner uuid.UUID) ([]DocumentTemplateRef, error) {
	rows, err := s.DB.Query(ctx, `SELECT DISTINCT template_slug, template_version FROM documents WHERE owner_id = $1 AND template_slug <> ''`, owner)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (DocumentTemplateRef, error) {
		var ref DocumentTemplateRef
		err := r.Scan(&ref.Slug, &ref.Version)
		return ref, err
	})
}

// DuplicateDocument copies a document of the same owner; the copy is sealed
// anew for its own row.
func (s *Store) DuplicateDocument(ctx context.Context, owner, id uuid.UUID) (Document, error) {
	d, err := s.GetDocument(ctx, owner, id)
	if err != nil {
		return d, err
	}
	return s.CopyDocument(ctx, owner, d)
}

// CopyDocument inserts a separate copy of a document already loaded for owner.
func (s *Store) CopyDocument(ctx context.Context, owner uuid.UUID, d Document) (Document, error) {
	const suffix = " (копия)"
	title := []rune(d.Title)
	if keep := 200 - len([]rune(suffix)); len(title) > keep {
		title = title[:keep]
	}
	return s.insertDoc(ctx, owner, d.TemplateSlug, d.TemplateVersion, string(title)+suffix, d.Draft, d.Data, d.Edits, d.Body, d.CheckFindings, d.CheckDecisions)
}

// DeleteDocument removes a document of the owner.
func (s *Store) DeleteDocument(ctx context.Context, owner, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM documents WHERE id = $1 AND owner_id = $2`, id, owner)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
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

const partyCols = "id, owner_id, kind, title, data_enc, created_at, updated_at, data, title_enc"

func (s *Store) scanParty(r pgx.Row) (Party, error) {
	var p Party
	var owner uuid.UUID
	var data, plain, encTitle []byte
	if err := r.Scan(&p.ID, &owner, &p.Kind, &p.Title, &data, &p.CreatedAt, &p.UpdatedAt, &plain, &encTitle); err != nil {
		return p, notFound(err)
	}
	var terr error
	if p.Title, terr = s.openString(rowKey{owner, p.ID}, colPartyTitle, encTitle, p.Title); terr != nil {
		return p, terr
	}
	raw := orEmpty(plain) // not yet encrypted
	if data != nil {
		var err error
		if raw, err = s.openJSON(rowKey{owner, p.ID}, colPartyData, data, "{}"); err != nil {
			return p, err
		}
	}
	return p, json.Unmarshal(raw, &p.Data)
}

func (s *Store) sealParty(k rowKey, data map[string]string) ([]byte, error) {
	if data == nil {
		data = map[string]string{}
	}
	raw, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	return s.sealJSON(k, colPartyData, raw)
}

// CreateParty stores a card.
func (s *Store) CreateParty(ctx context.Context, owner uuid.UUID, kind, title string, data map[string]string) (Party, error) {
	id := newID()
	enc, err := s.sealParty(rowKey{owner, id}, data)
	if err != nil {
		return Party{}, err
	}
	encTitle, err := s.sealString(rowKey{owner, id}, colPartyTitle, title)
	if err != nil {
		return Party{}, err
	}
	return s.scanParty(s.DB.QueryRow(ctx, `INSERT INTO parties (id, owner_id, kind, title, title_enc, data_enc) VALUES ($1, $2, $3, '', $4, $5) RETURNING `+partyCols,
		id, owner, kind, encTitle, enc))
}

// GetParty returns a card of the owner.
func (s *Store) GetParty(ctx context.Context, owner, id uuid.UUID) (Party, error) {
	return s.scanParty(s.DB.QueryRow(ctx, `SELECT `+partyCols+` FROM parties WHERE id = $1 AND owner_id = $2`, id, owner))
}

// UpdateParty replaces a card's fields (the whole card, so a not yet
// encrypted row is simply rewritten encrypted).
func (s *Store) UpdateParty(ctx context.Context, owner, id uuid.UUID, kind, title string, data map[string]string) (Party, error) {
	enc, err := s.sealParty(rowKey{owner, id}, data)
	if err != nil {
		return Party{}, err
	}
	encTitle, err := s.sealString(rowKey{owner, id}, colPartyTitle, title)
	if err != nil {
		return Party{}, err
	}
	return s.scanParty(s.DB.QueryRow(ctx, `UPDATE parties SET kind = $3, title = '', title_enc = $4, data_enc = $5, data = '{}', updated_at = now()
		WHERE id = $1 AND owner_id = $2 RETURNING `+partyCols, id, owner, kind, encTitle, enc))
}

// ListParties returns one page of the owner's cards.
func (s *Store) ListParties(ctx context.Context, owner uuid.UUID, limit, offset int) ([]Party, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+partyCols+` FROM parties WHERE owner_id = $1 ORDER BY updated_at DESC, id DESC LIMIT $2 OFFSET $3`, owner, limit, offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Party, error) { return s.scanParty(r) })
}

func (s *Store) CountParties(ctx context.Context, owner uuid.UUID) (int, error) {
	var total int
	err := s.DB.QueryRow(ctx, `SELECT count(*) FROM parties WHERE owner_id = $1`, owner).Scan(&total)
	return total, err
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
// Count reads the current window's count of key without adding to it.
func (s *Store) Count(ctx context.Context, key string, window time.Duration) (int, error) {
	w := int64(window.Seconds())
	var n int
	err := s.DB.QueryRow(ctx, `SELECT COALESCE((SELECT count FROM rate_buckets WHERE key = $1 AND bucket = $2), 0)`, key, now().Unix()/w*w).Scan(&n)
	return n, err
}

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
