package store

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/testutil"
)

// tplSlug returns a unique test slug deleted (with its versions) after the test.
func tplSlug(t *testing.T, s *Store) string {
	slug := "t-" + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = s.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug) })
	return slug
}

func publishedOf(t *testing.T, s *Store, slug string) *TemplateVersion {
	t.Helper()
	list, err := s.PublishedTemplateVersions(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	for i := range list {
		if list[i].Slug == slug {
			return &list[i]
		}
	}
	return nil
}

func TestSeedTemplateOnce(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	created, err := s.SeedTemplate(ctx, slug, "v1 source", false)
	if err != nil || !created {
		t.Fatalf("first seed: %v %v", created, err)
	}
	p := publishedOf(t, s, slug)
	if p == nil || p.Version != 1 || p.Status != TplDraft || p.Source != "v1 source" {
		t.Fatalf("published after seed: %+v", p)
	}
	created, err = s.SeedTemplate(ctx, slug, "other source", true)
	if err != nil || created {
		t.Fatalf("second seed must be a no-op: %v %v", created, err)
	}
	if v, _ := s.GetTemplateVersion(ctx, slug, 1); v.Source != "v1 source" {
		t.Fatal("seed overwrote the existing version")
	}
	if _, err := s.GetTemplateVersion(ctx, slug, 2); !errors.Is(err, ErrNotFound) {
		t.Fatal("seed created an extra version")
	}
}

func TestSaveVersionIncrementsAndKeepsPublished(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	_, _ = s.SeedTemplate(ctx, slug, "v1", false)
	v, err := s.SaveTemplateVersion(ctx, slug, "v2", uuid.Nil)
	if err != nil || v.Version != 2 || v.Status != TplDraft {
		t.Fatalf("save: %v %+v", err, v)
	}
	if p := publishedOf(t, s, slug); p == nil || p.Version != 1 {
		t.Fatalf("published must stay v1: %+v", p)
	}
	fresh := tplSlug(t, s)
	nv, err := s.SaveTemplateVersion(ctx, fresh, "new", uuid.Nil)
	if err != nil || nv.Version != 1 || publishedOf(t, s, fresh) != nil {
		t.Fatalf("new slug must be an unpublished v1: %v %+v", err, nv)
	}
}

func TestStatusReviewSetsWhoAndWhen(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	actor, _ := s.CreateUser(ctx, uniqueEmail(), "", "h")
	_, _ = s.SeedTemplate(ctx, slug, "v1", false)
	v, err := s.SetTemplateVersionStatus(ctx, slug, 1, TplReviewed, actor.ID)
	if err != nil || v.ReviewedBy == nil || *v.ReviewedBy != actor.ID || v.ReviewedAt == nil {
		t.Fatalf("reviewed: %v %+v", err, v)
	}
	v, err = s.SetTemplateVersionStatus(ctx, slug, 1, TplDraft, actor.ID)
	if err != nil || v.ReviewedBy != nil || v.ReviewedAt != nil {
		t.Fatalf("back to draft: %v %+v", err, v)
	}
	if _, err := s.SetTemplateVersionStatus(ctx, slug, 9, TplReview, actor.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing version: %v", err)
	}
}

func TestPublishAndUnpublish(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	_, _ = s.SeedTemplate(ctx, slug, "v1", false)
	_, _ = s.SaveTemplateVersion(ctx, slug, "v2", uuid.Nil)
	if err := s.PublishTemplateVersion(ctx, slug, 2); err != nil {
		t.Fatal(err)
	}
	if p := publishedOf(t, s, slug); p == nil || p.Version != 2 || p.PublishedAt == nil {
		t.Fatalf("publish v2: %+v", p)
	}
	if err := s.UnpublishTemplate(ctx, slug); err != nil {
		t.Fatal(err)
	}
	if publishedOf(t, s, slug) != nil {
		t.Fatal("unpublished template still listed")
	}
	if _, err := s.GetTemplateVersion(ctx, slug, 1); err != nil {
		t.Fatalf("old version must stay readable: %v", err)
	}
	if err := s.PublishTemplateVersion(ctx, slug, 7); !errors.Is(err, ErrNotFound) {
		t.Fatalf("publish missing version: %v", err)
	}
}

func TestListTemplatesAdmin(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	_, _ = s.SeedTemplate(ctx, slug, "v1", false)
	_, _ = s.SaveTemplateVersion(ctx, slug, "v2", uuid.Nil)
	rows, err := s.ListTemplatesAdmin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Slug == slug {
			if r.LatestVersion != 2 || r.LatestStatus != TplDraft || r.PublishedVersion == nil || *r.PublishedVersion != 1 || r.LatestSource != "v2" {
				t.Fatalf("row: %+v", r)
			}
			return
		}
	}
	t.Fatal("template not listed")
}

func TestListTemplateVersions(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	_, _ = s.SeedTemplate(ctx, slug, "v1", false)
	_, _ = s.SaveTemplateVersion(ctx, slug, "v2", uuid.Nil)
	vs, err := s.ListTemplateVersions(ctx, slug)
	if err != nil || len(vs) != 2 || vs[0].Version != 2 || vs[1].Version != 1 || vs[0].Source != "" {
		t.Fatalf("versions: %v %+v", err, vs)
	}
	if ok, _ := s.TemplateExists(ctx, slug); !ok {
		t.Fatal("exists")
	}
	if ok, _ := s.TemplateExists(ctx, "nope-"+uuid.NewString()[:6]); ok {
		t.Fatal("not exists")
	}
}

func TestCreateTemplateOnlyOnce(t *testing.T) {
	s := New(testutil.DB(t))
	ctx := context.Background()
	slug := tplSlug(t, s)
	var wg sync.WaitGroup
	errs := make([]error, 5)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, errs[i] = s.CreateTemplate(ctx, slug, "src", uuid.Nil)
		}(i)
	}
	wg.Wait()
	ok, exists := 0, 0
	for _, err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrTemplateExists):
			exists++
		default:
			t.Fatal(err)
		}
	}
	if ok != 1 || exists != 4 {
		t.Fatalf("ok=%d exists=%d", ok, exists)
	}
}
