package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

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

func TestSeedHonoursYAMLStatus(t *testing.T) {
	ts, st := newTplService(t)
	ctx := context.Background()
	raw, err := os.ReadFile(filepath.Join(repoTemplates, "zaym.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"reviewed", "draft"} {
		slug := "seed-" + status + "-" + uuid.NewString()[:8]
		src := strings.Replace(string(raw), "slug: zaym", "slug: "+slug, 1)
		src = regexp.MustCompile(`(?m)^status: .*$`).ReplaceAllString(src, "status: "+status)
		src = regexp.MustCompile(`(?m)^reviewed_at: .*\n`).ReplaceAllString(src, "")
		if status == "reviewed" {
			src = strings.Replace(src, "status: reviewed\n", "status: reviewed\nreviewed_at: \"2026-12-09\"\n", 1)
		}
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, slug+".yaml"), []byte(src), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = st.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug)
			_ = ts.Reload(context.Background())
		})
		if n, err := ts.Seed(ctx, dir); err != nil || n != 1 {
			t.Fatalf("%s: seed %d %v", status, n, err)
		}
		v, err := st.GetTemplateVersion(ctx, slug, 1)
		if err != nil {
			t.Fatal(err)
		}
		want := store.TplDraft
		if status == "reviewed" {
			want = store.TplReviewed
		}
		if v.Status != want {
			t.Errorf("yaml %q: stored status %q, want %q", status, v.Status, want)
		}
		if (status == "reviewed") != (v.ReviewedAt != nil) {
			t.Errorf("yaml %q: reviewed_at = %v", status, v.ReviewedAt)
		}
	}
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

// testTemplate seeds a copy of a repo template under a unique slug and
// deletes it with all its versions when the test ends, so tests never touch
// the real templates in the shared database.
func testTemplate(t *testing.T, ts *TemplateService, st *store.Store, base string) string {
	t.Helper()
	ctx := context.Background()
	slug := base + "-" + uuid.NewString()[:8]
	raw, err := os.ReadFile(filepath.Join(repoTemplates, base+".yaml"))
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(raw), "slug: "+base, "slug: "+slug, 1)
	if _, err := st.SeedTemplate(ctx, slug, src, false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = st.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug)
		_ = ts.Reload(context.Background())
	})
	if err := ts.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	return slug
}

// publishCopy saves an edited copy of slug's published source as a new
// version, publishes it and reloads; returns the new version number.
func publishCopy(t *testing.T, ts *TemplateService, st *store.Store, slug, from, to string) int {
	t.Helper()
	ctx := context.Background()
	prev, ok := ts.Published().Get(slug)
	if !ok {
		t.Fatalf("%s not published", slug)
	}
	cur, err := st.GetTemplateVersion(ctx, slug, prev.Version)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(cur.Source, from) {
		t.Fatalf("%q not found in %s", from, slug)
	}
	v, err := st.SaveTemplateVersion(ctx, slug, strings.Replace(cur.Source, from, to, 1), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.PublishTemplateVersion(ctx, slug, v.Version); err != nil {
		t.Fatal(err)
	}
	if err := ts.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	return v.Version
}

func TestReloadPicksNewPublishedVersion(t *testing.T) {
	ts, st := newTplService(t)
	slug := testTemplate(t, ts, st, "zaym")
	old, _ := ts.Published().Get(slug)
	v := publishCopy(t, ts, st, slug, "title: Договор займа с распиской", "title: Заём (новая редакция)")
	cur, _ := ts.Published().Get(slug)
	if cur.Title != "Заём (новая редакция)" || cur.Version != v {
		t.Fatalf("published after reload: %q v%d", cur.Title, cur.Version)
	}
	prev, err := ts.Version(context.Background(), slug, old.Version)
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
	t.Cleanup(func() { _, _ = st.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug) })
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
	slug := testTemplate(t, ts, st, "zaym")
	cur, _ := st.GetTemplateVersion(context.Background(), slug, 1)
	v, err := st.SaveTemplateVersion(context.Background(), slug, cur.Source, uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ts.PublicVersion(context.Background(), slug, v.Version); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("draft must not be public: %v", err)
	}
	if _, err := ts.Version(context.Background(), slug, v.Version); err != nil {
		t.Fatalf("draft must be readable internally: %v", err)
	}
}

func TestInvalidateDropsCachedVersion(t *testing.T) {
	ts, st := newTplService(t)
	slug := testTemplate(t, ts, st, "zaym")
	ctx := context.Background()
	if v, err := ts.Version(ctx, slug, 1); err != nil || v.Status != "draft" {
		t.Fatalf("cached: %v", err)
	}
	if _, err := st.SetTemplateVersionStatus(ctx, slug, 1, store.TplReviewed, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	ts.Invalidate(slug, 1)
	if v, _ := ts.Version(ctx, slug, 1); v.Status != "reviewed" {
		t.Fatalf("status after invalidate: %q", v.Status)
	}
}

func TestReloadConcurrent(t *testing.T) {
	ts, _ := newTplService(t)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = ts.Reload(context.Background())
		}()
	}
	wg.Wait()
	if len(ts.Published().List()) == 0 {
		t.Fatal("registry empty after concurrent reloads")
	}
}

// Another API instance changed templates in the shared database: Refresh
// brings this instance's registry and cached versions up to date.
func TestRefreshSeesChangesFromAnotherInstance(t *testing.T) {
	ts1, st := newTplService(t)
	slug := testTemplate(t, ts1, st, "zaym")
	ctx := context.Background()
	ts2 := NewTemplateService(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := ts2.Reload(ctx); err != nil {
		t.Fatal(err)
	}
	if v, err := ts2.Version(ctx, slug, 1); err != nil || v.Status != "draft" {
		t.Fatalf("cached on the second instance: %v", err)
	}
	if _, err := st.SetTemplateVersionStatus(ctx, slug, 1, store.TplReviewed, uuid.Nil); err != nil {
		t.Fatal(err)
	}
	if err := st.UnpublishTemplate(ctx, slug); err != nil {
		t.Fatal(err)
	}
	if err := ts2.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	if v, _ := ts2.Version(ctx, slug, 1); v.Status != "reviewed" {
		t.Fatalf("status after refresh: %q", v.Status)
	}
	if _, ok := ts2.Published().Get(slug); ok {
		t.Fatal("unpublished template still listed after refresh")
	}
}

// A database failure during refresh keeps what the instance already has:
// the catalog never empties because of it.
func TestRefreshKeepsRegistryOnDBError(t *testing.T) {
	ts, st := newTplService(t)
	before := len(ts.Published().List())
	p, ok := ts.Published().Get("zaym")
	if !ok {
		t.Fatal("zaym not published")
	}
	if _, err := ts.Version(context.Background(), "zaym", p.Version); err != nil {
		t.Fatal(err)
	}
	st.DB.Close()
	if err := ts.Refresh(context.Background()); err == nil {
		t.Fatal("refresh on a closed pool must fail")
	}
	if got := len(ts.Published().List()); got != before || before == 0 {
		t.Fatalf("registry after failed refresh: %d, before %d", got, before)
	}
	if _, err := ts.Version(context.Background(), "zaym", p.Version); err != nil {
		t.Fatalf("cached version lost after failed refresh: %v", err)
	}
}

func TestRunRefreshesUntilCancelled(t *testing.T) {
	ts1, st := newTplService(t)
	slug := testTemplate(t, ts1, st, "zaym")
	ts2 := NewTemplateService(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := ts2.Reload(context.Background()); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var errs atomic.Int32
	go func() { ts2.run(ctx, 10*time.Millisecond, func(error) { errs.Add(1) }); close(done) }()
	// Stop the loop even if the test fails early, before its database closes.
	t.Cleanup(func() { cancel(); <-done })
	if err := st.UnpublishTemplate(context.Background(), slug); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for _, ok := ts2.Published().Get(slug); ok; _, ok = ts2.Published().Get(slug) {
		if time.Now().After(deadline) {
			t.Fatal("loop did not pick up the change")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("loop did not stop on cancel")
	}
	if n := errs.Load(); n != 0 {
		t.Fatalf("loop reported %d errors", n)
	}
}

// A version read from the database just before a Refresh must not be cached
// after it: the cache would keep the old review status indefinitely.
func TestReadDuringRefreshIsNotCached(t *testing.T) {
	ts, st := newTplService(t)
	slug := testTemplate(t, ts, st, "zaym")
	ctx := context.Background()
	var once sync.Once
	ts.afterRead = func() {
		once.Do(func() {
			if _, err := st.SetTemplateVersionStatus(ctx, slug, 1, store.TplReviewed, uuid.Nil); err != nil {
				t.Error(err)
			}
			if err := ts.Refresh(ctx); err != nil {
				t.Error(err)
			}
		})
	}
	if _, err := ts.Version(ctx, slug, 1); err != nil {
		t.Fatal(err)
	}
	if v, _ := ts.Version(ctx, slug, 1); v.Status != "reviewed" {
		t.Fatalf("status cached from before the refresh: %q", v.Status)
	}
}

// Reload runs every 30 s on every instance: a broken published version is
// logged once, not on every pass.
func TestBrokenVersionLoggedOnce(t *testing.T) {
	var buf strings.Builder // Refresh logs synchronously
	st := store.New(testutil.DB(t))
	ts := NewTemplateService(st, slog.New(slog.NewTextHandler(&buf, nil)))
	slug := "broken-" + uuid.NewString()[:8]
	if _, err := st.SeedTemplate(context.Background(), slug, "slug: [oops", false); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = st.DB.Exec(context.Background(), `DELETE FROM templates WHERE slug = $1`, slug) })
	for i := 0; i < 3; i++ {
		if err := ts.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if n := strings.Count(buf.String(), "slug="+slug); n != 1 {
		t.Fatalf("broken version logged %d times, want 1", n)
	}
}
