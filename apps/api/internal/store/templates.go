package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// Template version statuses.
const (
	TplDraft    = "draft"
	TplReview   = "review"
	TplReviewed = "reviewed"
)

// ValidTplStatus reports whether s is a known version status.
func ValidTplStatus(s string) bool { return s == TplDraft || s == TplReview || s == TplReviewed }

// TemplateVersion is one immutable saved version of a template.
type TemplateVersion struct {
	Slug        string     `json:"slug"`
	Version     int        `json:"version"`
	Source      string     `json:"source"`
	Status      string     `json:"status"`
	ReviewedBy  *uuid.UUID `json:"reviewedBy,omitempty"`
	ReviewedAt  *time.Time `json:"reviewedAt,omitempty"`
	CreatedBy   *uuid.UUID `json:"createdBy,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
	PublishedAt *time.Time `json:"publishedAt,omitempty"`
}

const tvCols = "v.slug, v.version, v.source, v.status, v.reviewed_by, v.reviewed_at, v.created_by, v.created_at, v.published_at"

func scanTV(r pgx.Row) (TemplateVersion, error) {
	var v TemplateVersion
	err := r.Scan(&v.Slug, &v.Version, &v.Source, &v.Status, &v.ReviewedBy, &v.ReviewedAt, &v.CreatedBy, &v.CreatedAt, &v.PublishedAt)
	return v, notFound(err)
}

func nilUUID(id uuid.UUID) any {
	if id == uuid.Nil {
		return nil
	}
	return id
}

// SeedTemplate creates and publishes version 1 if the slug is new.
// Existing templates are never touched (the database is the source of truth).
func (s *Store) SeedTemplate(ctx context.Context, slug, source string, reviewed bool) (bool, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `INSERT INTO templates (slug, published_version) VALUES ($1, 1) ON CONFLICT (slug) DO NOTHING`, slug)
	if err != nil || tag.RowsAffected() == 0 {
		return false, err
	}
	status, reviewedAt := TplDraft, any(nil)
	if reviewed {
		status, reviewedAt = TplReviewed, time.Now()
	}
	if _, err := tx.Exec(ctx, `INSERT INTO template_versions (slug, version, source, status, reviewed_at, published_at)
		VALUES ($1, 1, $2, $3, $4, now())`, slug, source, status, reviewedAt); err != nil {
		return false, err
	}
	return true, tx.Commit(ctx)
}

// PublishedTemplateVersions returns the published version of every template.
func (s *Store) PublishedTemplateVersions(ctx context.Context) ([]TemplateVersion, error) {
	rows, err := s.DB.Query(ctx, `SELECT `+tvCols+` FROM templates t
		JOIN template_versions v ON v.slug = t.slug AND v.version = t.published_version ORDER BY t.slug`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TemplateVersion, error) { return scanTV(r) })
}

// GetTemplateVersion returns one saved version.
func (s *Store) GetTemplateVersion(ctx context.Context, slug string, version int) (TemplateVersion, error) {
	return scanTV(s.DB.QueryRow(ctx, `SELECT `+tvCols+` FROM template_versions v WHERE v.slug = $1 AND v.version = $2`, slug, version))
}

// Errors for template writes.
var (
	ErrTemplateExists = errors.New("template exists")
	ErrStaleVersion   = errors.New("template changed since base version")
)

// CreateTemplate creates a new unpublished template with version 1; a slug
// that already exists gives ErrTemplateExists (safe under concurrency).
func (s *Store) CreateTemplate(ctx context.Context, slug, source string, actor uuid.UUID) (TemplateVersion, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return TemplateVersion{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO templates (slug) VALUES ($1)`, slug); err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == "23505" {
			return TemplateVersion{}, ErrTemplateExists
		}
		return TemplateVersion{}, err
	}
	v, err := scanTV(tx.QueryRow(ctx, `INSERT INTO template_versions AS v (slug, version, source, status, created_by)
		VALUES ($1, 1, $2, 'draft', $3) RETURNING `+tvCols, slug, source, nilUUID(actor)))
	if err != nil {
		return TemplateVersion{}, err
	}
	return v, tx.Commit(ctx)
}

// SaveTemplateVersionAfter saves a new version only if the latest version is
// still base (optimistic concurrency); otherwise ErrStaleVersion.
func (s *Store) SaveTemplateVersionAfter(ctx context.Context, slug, source string, actor uuid.UUID, base int) (TemplateVersion, error) {
	return s.saveVersion(ctx, slug, source, actor, base)
}

// SaveTemplateVersion stores a new draft version (max+1). A new slug creates
// an unpublished template.
func (s *Store) SaveTemplateVersion(ctx context.Context, slug, source string, actor uuid.UUID) (TemplateVersion, error) {
	return s.saveVersion(ctx, slug, source, actor, 0)
}

func (s *Store) saveVersion(ctx context.Context, slug, source string, actor uuid.UUID, base int) (TemplateVersion, error) {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return TemplateVersion{}, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `INSERT INTO templates (slug) VALUES ($1) ON CONFLICT (slug) DO NOTHING`, slug); err != nil {
		return TemplateVersion{}, err
	}
	// Lock the template row so concurrent saves get distinct numbers.
	if _, err := tx.Exec(ctx, `SELECT 1 FROM templates WHERE slug = $1 FOR UPDATE`, slug); err != nil {
		return TemplateVersion{}, err
	}
	if base > 0 {
		var latest int
		if err := tx.QueryRow(ctx, `SELECT COALESCE(max(version), 0) FROM template_versions WHERE slug = $1`, slug).Scan(&latest); err != nil {
			return TemplateVersion{}, err
		}
		if latest != base {
			return TemplateVersion{}, ErrStaleVersion
		}
	}
	v, err := scanTV(tx.QueryRow(ctx, `INSERT INTO template_versions AS v (slug, version, source, status, created_by)
		VALUES ($1, (SELECT COALESCE(max(version), 0) + 1 FROM template_versions WHERE slug = $1), $2, 'draft', $3)
		RETURNING `+tvCols, slug, source, nilUUID(actor)))
	if err != nil {
		return TemplateVersion{}, err
	}
	return v, tx.Commit(ctx)
}

// SetTemplateVersionStatus changes a version's review status; "reviewed"
// records who and when, other statuses clear it.
func (s *Store) SetTemplateVersionStatus(ctx context.Context, slug string, version int, status string, actor uuid.UUID) (TemplateVersion, error) {
	if !ValidTplStatus(status) {
		return TemplateVersion{}, errors.New("invalid template status")
	}
	return scanTV(s.DB.QueryRow(ctx, `UPDATE template_versions AS v SET status = $3,
		reviewed_by = CASE WHEN $3 = 'reviewed' THEN $4::uuid ELSE NULL END,
		reviewed_at = CASE WHEN $3 = 'reviewed' THEN now() ELSE NULL END
		WHERE v.slug = $1 AND v.version = $2 RETURNING `+tvCols, slug, version, status, nilUUID(actor)))
}

// PublishTemplateVersion makes a version the published one.
func (s *Store) PublishTemplateVersion(ctx context.Context, slug string, version int) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `UPDATE template_versions SET published_at = COALESCE(published_at, now()) WHERE slug = $1 AND version = $2`, slug, version)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	if _, err := tx.Exec(ctx, `UPDATE templates SET published_version = $2 WHERE slug = $1`, slug, version); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// UnpublishTemplate removes a template from the site; versions stay readable.
func (s *Store) UnpublishTemplate(ctx context.Context, slug string) error {
	tag, err := s.DB.Exec(ctx, `UPDATE templates SET published_version = NULL WHERE slug = $1`, slug)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// TemplateRow is a template in the admin list.
type TemplateRow struct {
	Slug             string    `json:"slug"`
	Title            string    `json:"title"`
	PublishedVersion *int      `json:"publishedVersion"`
	LatestVersion    int       `json:"latestVersion"`
	LatestStatus     string    `json:"latestStatus"`
	LatestSource     string    `json:"-"`
	UpdatedAt        time.Time `json:"updatedAt"`
}

// ListTemplatesAdmin returns every template with its latest version.
func (s *Store) ListTemplatesAdmin(ctx context.Context) ([]TemplateRow, error) {
	rows, err := s.DB.Query(ctx, `SELECT t.slug, t.published_version, v.version, v.status, v.source, v.created_at
		FROM templates t JOIN LATERAL (
			SELECT version, status, source, created_at FROM template_versions WHERE slug = t.slug ORDER BY version DESC LIMIT 1
		) v ON true ORDER BY t.slug`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TemplateRow, error) {
		var t TemplateRow
		err := r.Scan(&t.Slug, &t.PublishedVersion, &t.LatestVersion, &t.LatestStatus, &t.LatestSource, &t.UpdatedAt)
		return t, err
	})
}

// ListTemplateVersions returns a template's versions, newest first, without source.
func (s *Store) ListTemplateVersions(ctx context.Context, slug string) ([]TemplateVersion, error) {
	rows, err := s.DB.Query(ctx, `SELECT v.slug, v.version, '', v.status, v.reviewed_by, v.reviewed_at, v.created_by, v.created_at, v.published_at
		FROM template_versions v WHERE v.slug = $1 ORDER BY v.version DESC`, slug)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (TemplateVersion, error) { return scanTV(r) })
}

// TemplateExists reports whether a template with this slug exists.
func (s *Store) TemplateExists(ctx context.Context, slug string) (bool, error) {
	var ok bool
	err := s.DB.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM templates WHERE slug = $1)`, slug).Scan(&ok)
	return ok, err
}
