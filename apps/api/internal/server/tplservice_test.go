package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/testutil"
	"github.com/dogovor-ai/api/internal/tmpl"
)

var repoTemplates = filepath.Join("..", "..", "..", "..", "templates")

func newTplService(t *testing.T) (*TemplateService, *store.Store) {
	t.Helper()
	st := store.New(testutil.DB(t))
	ts := NewTemplateService(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if _, err := ts.Seed(context.Background(), repoTemplates); err != nil {
		t.Fatal(err)
	}
	if err := ts.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	return ts, st
}

func TestSeedFromRepoIsIdempotent(t *testing.T) {
	ts, _ := newTplService(t)
	n, err := ts.Seed(context.Background(), repoTemplates)
	if err != nil || n != 0 {
		t.Fatalf("second seed: %d %v", n, err)
	}
	for _, slug := range []string{"trudovoy-dogovor", "okazanie-uslug", "arenda-zhilya", "kuplya-prodazha", "zaym", "doverennost"} {
		if _, ok := ts.Published().Get(slug); !ok {
			t.Errorf("%s not published", slug)
		}
	}
}

func TestGoldenFromDatabase(t *testing.T) {
	ts, _ := newTplService(t)
	for _, tp := range ts.Published().List() {
		raw, err := os.ReadFile(filepath.Join(repoTemplates, "testdata", tp.Slug+".json"))
		if err != nil {
			continue // templates created in other tests have no fixture
		}
		var data tmpl.Data
		_ = json.Unmarshal(raw, &data)
		want, _ := os.ReadFile(filepath.Join(repoTemplates, "testdata", tp.Slug+".golden.txt"))
		if got := tmpl.Render(tp, data, tmpl.Edits{}).Text(); got != string(want) {
			t.Errorf("%s: render from database differs from golden file", tp.Slug)
		}
	}
}

// publishCopy saves a modified copy of a repo template as a new version of
// slug, publishes it and returns a func restoring the previous publication.
func publishCopy(t *testing.T, ts *TemplateService, st *store.Store, slug, from, to string) (int, func()) {
	t.Helper()
	ctx := context.Background()
	prev, ok := ts.Published().Get(slug)
	if !ok {
		t.Fatalf("%s not published", slug)
	}
	raw, _ := os.ReadFile(filepath.Join(repoTemplates, slug+".yaml"))
	v, err := st.SaveTemplateVersion(ctx, slug, strings.Replace(string(raw), from, to, 1), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.PublishTemplateVersion(ctx, slug, v.Version); err != nil {
		t.Fatal(err)
	}
	if err := ts.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	return v.Version, func() {
		_ = st.PublishTemplateVersion(ctx, slug, prev.Version)
		_ = ts.Reload(ctx)
	}
}

func TestReloadPicksNewPublishedVersion(t *testing.T) {
	ts, st := newTplService(t)
	old, _ := ts.Published().Get("zaym")
	v, restore := publishCopy(t, ts, st, "zaym", "title: Договор займа с распиской", "title: Заём (новая редакция)")
	defer restore()
	cur, _ := ts.Published().Get("zaym")
	if cur.Title != "Заём (новая редакция)" || cur.Version != v {
		t.Fatalf("published after reload: %q v%d", cur.Title, cur.Version)
	}
	prev, err := ts.Version(context.Background(), "zaym", old.Version)
	if err != nil || prev.Title != "Договор займа с распиской" {
		t.Fatalf("old version: %v %q", err, prev.Title)
	}
}

func TestBrokenVersionIsSkipped(t *testing.T) {
	ts, st := newTplService(t)
	slug := "broken-" + uuid.NewString()[:8]
	if _, err := st.SeedTemplate(context.Background(), slug, "slug: [oops", false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.UnpublishTemplate(context.Background(), slug) })
	if err := ts.Reload(context.Background()); err != nil {
		t.Fatalf("reload must not fail on a broken version: %v", err)
	}
	if _, ok := ts.Published().Get(slug); ok {
		t.Fatal("broken template published")
	}
	if _, ok := ts.Published().Get("zaym"); !ok {
		t.Fatal("other templates must stay published")
	}
}

func TestPublicVersionHidesDrafts(t *testing.T) {
	ts, st := newTplService(t)
	raw, _ := os.ReadFile(filepath.Join(repoTemplates, "zaym.yaml"))
	v, err := st.SaveTemplateVersion(context.Background(), "zaym", string(raw), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.PublicVersion(context.Background(), "zaym", v.Version); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("draft must not be public: %v", err)
	}
	if _, err := ts.Version(context.Background(), "zaym", v.Version); err != nil {
		t.Fatalf("draft must be readable internally: %v", err)
	}
}
