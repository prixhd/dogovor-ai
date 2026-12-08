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

// ErrSlugTaken is returned for a duplicate article address.
var ErrSlugTaken = errors.New("slug taken")

// Article is a blog article written in Markdown.
type Article struct {
	ID             uuid.UUID  `json:"id"`
	Slug           string     `json:"slug"`
	Title          string     `json:"title"`
	Body           string     `json:"body"`
	Cover          string     `json:"cover"`
	SEOTitle       string     `json:"seoTitle"`
	SEODescription string     `json:"seoDescription"`
	Tags           []string   `json:"tags"`
	Templates      []string   `json:"templates"`
	AuthorID       *uuid.UUID `json:"authorId,omitempty"`
	AuthorName     string     `json:"authorName"`
	Status         string     `json:"status"`
	PublishedAt    *time.Time `json:"publishedAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
	UpdatedAt      time.Time  `json:"updatedAt"`
}

// ArticleFields are the editable fields.
type ArticleFields struct {
	Title, Slug, Body, Cover, SEOTitle, SEODescription string
	Tags, Templates                                    []string
}

// ArticleQuery filters the list.
type ArticleQuery struct {
	Published bool
	Tag, Q    string
}

const articleCols = `a.id, a.slug, a.title, a.body, a.cover, a.seo_title, a.seo_description, a.tags, a.templates,
	a.author_id, u.name, u.name_enc, a.status, a.published_at, a.created_at, a.updated_at`

const articleFrom = ` FROM articles a LEFT JOIN users u ON u.id = a.author_id `

// scanArticle reads articleCols; the author's name is sealed with the
// author's account.
func (s *Store) scanArticle(r pgx.Row) (Article, error) {
	var a Article
	var name *string
	var nameEnc []byte
	if err := r.Scan(&a.ID, &a.Slug, &a.Title, &a.Body, &a.Cover, &a.SEOTitle, &a.SEODescription, &a.Tags, &a.Templates,
		&a.AuthorID, &name, &nameEnc, &a.Status, &a.PublishedAt, &a.CreatedAt, &a.UpdatedAt); err != nil {
		return a, notFound(err)
	}
	if a.AuthorID == nil {
		return a, nil
	}
	var err error
	a.AuthorName, err = s.openString(rowKey{*a.AuthorID, *a.AuthorID}, colUserName, nameEnc, deref(name))
	return a, err
}

func slugErr(err error) error {
	var pg *pgconn.PgError
	if errors.As(err, &pg) && pg.Code == "23505" {
		return ErrSlugTaken
	}
	return err
}

// CreateArticle starts a draft.
func (s *Store) CreateArticle(ctx context.Context, author uuid.UUID, title, slug string) (Article, error) {
	id := newID()
	if _, err := s.DB.Exec(ctx, `INSERT INTO articles (id, slug, title, author_id) VALUES ($1, $2, $3, $4)`, id, slug, title, author); err != nil {
		return Article{}, slugErr(err)
	}
	return s.GetArticle(ctx, id)
}

// GetArticle returns any article by id (admin).
func (s *Store) GetArticle(ctx context.Context, id uuid.UUID) (Article, error) {
	return s.scanArticle(s.DB.QueryRow(ctx, `SELECT `+articleCols+articleFrom+`WHERE a.id = $1`, id))
}

// ArticleBySlug returns an article by address; onlyPublished hides drafts.
func (s *Store) ArticleBySlug(ctx context.Context, slug string, onlyPublished bool) (Article, error) {
	return s.scanArticle(s.DB.QueryRow(ctx, `SELECT `+articleCols+articleFrom+`WHERE a.slug = $1 AND (NOT $2 OR a.status = 'published')`, slug, onlyPublished))
}

// UpdateArticle saves the editable fields.
func (s *Store) UpdateArticle(ctx context.Context, id uuid.UUID, f ArticleFields) (Article, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE articles SET title = $2, slug = $3, body = $4, cover = $5, seo_title = $6, seo_description = $7,
		tags = $8, templates = $9, updated_at = now() WHERE id = $1`, id, f.Title, f.Slug, f.Body, f.Cover, f.SEOTitle, f.SEODescription, f.Tags, f.Templates)
	if err != nil {
		return Article{}, slugErr(err)
	}
	if tag.RowsAffected() == 0 {
		return Article{}, ErrNotFound
	}
	return s.GetArticle(ctx, id)
}

// SetArticleStatus publishes or hides an article; the publication date is
// set on the first publication only.
func (s *Store) SetArticleStatus(ctx context.Context, id uuid.UUID, status string) (Article, error) {
	tag, err := s.DB.Exec(ctx, `UPDATE articles SET status = $2, updated_at = now(),
		published_at = CASE WHEN $2 = 'published' THEN coalesce(published_at, now()) ELSE published_at END WHERE id = $1`, id, status)
	if err != nil {
		return Article{}, err
	}
	if tag.RowsAffected() == 0 {
		return Article{}, ErrNotFound
	}
	return s.GetArticle(ctx, id)
}

// DeleteArticle removes an article.
func (s *Store) DeleteArticle(ctx context.Context, id uuid.UUID) error {
	tag, err := s.DB.Exec(ctx, `DELETE FROM articles WHERE id = $1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ListArticles returns articles, newest first (published by publication date).
func (s *Store) ListArticles(ctx context.Context, q ArticleQuery) ([]Article, error) {
	like := ""
	if q.Q = strings.TrimSpace(q.Q); q.Q != "" {
		like = "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(q.Q) + "%"
	}
	rows, err := s.DB.Query(ctx, `SELECT `+articleCols+articleFrom+`
		WHERE (NOT $1 OR a.status = 'published')
		  AND ($2 = '' OR $2 = ANY(a.tags))
		  AND ($3 = '' OR a.title ILIKE $3 OR a.seo_description ILIKE $3 OR a.body ILIKE $3)
		ORDER BY coalesce(a.published_at, a.updated_at) DESC LIMIT 1000`, q.Published, q.Tag, like)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Article, error) { return s.scanArticle(r) })
}

// ArticleTags lists tags of published articles, most used first.
func (s *Store) ArticleTags(ctx context.Context) ([]string, error) {
	rows, err := s.DB.Query(ctx, `SELECT t FROM articles, unnest(tags) t WHERE status = 'published' GROUP BY t ORDER BY count(*) DESC, t LIMIT 50`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
