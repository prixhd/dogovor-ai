package store

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/testutil"
)

func TestArticles(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	u, _ := s.CreateUser(ctx, uniqueEmail(), "Автор", "h")
	slug := "test-" + uuid.NewString()[:8]
	a, err := s.CreateArticle(ctx, u.ID, "Как составить договор", slug)
	if err != nil || a.Status != "draft" || a.PublishedAt != nil {
		t.Fatalf("create: %v %+v", err, a)
	}
	t.Cleanup(func() { _ = s.DeleteArticle(ctx, a.ID) })
	if _, err := s.CreateArticle(ctx, u.ID, "Дубль", slug); !errors.Is(err, ErrSlugTaken) {
		t.Fatalf("duplicate slug: %v", err)
	}
	tag := "тег-" + uuid.NewString()[:6]
	a, err = s.UpdateArticle(ctx, a.ID, ArticleFields{Title: "Как составить договор аренды", Slug: slug, Body: "Текст про аренду", SEODescription: "Описание", Tags: []string{tag}, Templates: []string{"arenda-zhilya"}})
	if err != nil || a.Title != "Как составить договор аренды" || len(a.Tags) != 1 {
		t.Fatalf("update: %v %+v", err, a)
	}
	if _, err := s.ArticleBySlug(ctx, slug, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("draft must be hidden: %v", err)
	}
	a, _ = s.SetArticleStatus(ctx, a.ID, "published")
	first := a.PublishedAt
	if first == nil {
		t.Fatal("published_at not set")
	}
	_, _ = s.SetArticleStatus(ctx, a.ID, "draft")
	a, _ = s.SetArticleStatus(ctx, a.ID, "published")
	if !a.PublishedAt.Equal(*first) {
		t.Fatal("published_at must be set only once")
	}
	if got, err := s.ArticleBySlug(ctx, slug, true); err != nil || got.ID != a.ID {
		t.Fatalf("by slug: %v", err)
	}
	for _, q := range []ArticleQuery{{Published: true, Tag: tag}, {Published: true, Q: "АРЕНДЫ"}} {
		list, err := s.ListArticles(ctx, q)
		found := false
		for _, x := range list {
			found = found || x.ID == a.ID
		}
		if err != nil || !found {
			t.Fatalf("list %+v: %v %d", q, err, len(list))
		}
	}
	if tags, _ := s.ArticleTags(ctx); !contains(tags, tag) {
		t.Fatalf("tags: %v", tags)
	}
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}
