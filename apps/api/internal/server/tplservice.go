package server

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/tmpl"
)

// TemplateService serves templates stored in the database: the registry of
// published versions (swapped atomically on Reload) and a cache of parsed
// versions. A version's text never changes, but its review status can: the
// cache is dropped by Invalidate (this instance) and Refresh (changes made
// through any instance), and gen keeps a read that raced with them out.
type TemplateService struct {
	st        *store.Store
	log       *slog.Logger
	published atomic.Pointer[tmpl.Registry]
	versions  sync.Map      // "slug@version" -> cachedVersion
	reloadMu  sync.Mutex    // one Reload at a time, so a stale list never wins
	afterRead func()        // tests only: runs between a version's DB read and caching it
	gen       atomic.Uint64 // bumped by Invalidate and Refresh; a read from an older gen is not cached
	skipped   sync.Map      // "slug@version" of broken versions already logged
}

// NewTemplateService creates a service with an empty registry.
func NewTemplateService(st *store.Store, log *slog.Logger) *TemplateService {
	ts := &TemplateService{st: st, log: log}
	ts.published.Store(tmpl.NewRegistry(nil))
	return ts
}

// Seed stores every *.yaml template from dir whose slug is not in the
// database yet. Existing templates are never changed.
func (ts *TemplateService) Seed(ctx context.Context, dir string) (int, error) {
	paths, err := filepath.Glob(filepath.Join(dir, "*.yaml"))
	if err != nil {
		return 0, err
	}
	n := 0
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			return n, err
		}
		t, err := tmpl.Parse(raw)
		if err != nil {
			return n, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
		// The YAML status is the owner's decision (09.12); the admin can still change it.
		created, err := ts.st.SeedTemplate(ctx, t.Slug, string(raw), t.Status == "reviewed")
		if err != nil {
			return n, err
		}
		if created {
			n++
		}
	}
	return n, nil
}

// parse turns a stored version into a template; database metadata wins over
// the version/status/reviewed_at written in the YAML.
func parseVersion(v store.TemplateVersion) (*tmpl.Template, error) {
	t, err := tmpl.Parse([]byte(v.Source))
	if err != nil {
		return nil, err
	}
	if t.Slug != v.Slug {
		return nil, fmt.Errorf("slug %q in source differs from %q", t.Slug, v.Slug)
	}
	t.Version = v.Version
	t.Status, t.ReviewedAt = "draft", ""
	if v.Status == store.TplReviewed {
		t.Status = "reviewed"
		if v.ReviewedAt != nil {
			t.ReviewedAt = v.ReviewedAt.UTC().Format("2006-01-02")
		}
	}
	return t, nil
}

// Reload rebuilds the registry of published templates. A version that does
// not parse is skipped and logged; the rest keep working.
func (ts *TemplateService) Reload(ctx context.Context) error {
	ts.reloadMu.Lock()
	defer ts.reloadMu.Unlock()
	rows, err := ts.st.PublishedTemplateVersions(ctx)
	if err != nil {
		return err
	}
	list := make([]*tmpl.Template, 0, len(rows))
	for _, v := range rows {
		t, err := parseVersion(v)
		if err != nil {
			// Reload runs every 30 s: log each broken version once.
			if _, seen := ts.skipped.LoadOrStore(fmt.Sprintf("%s@%d", v.Slug, v.Version), true); !seen {
				ts.log.Error("template version skipped", "slug", v.Slug, "version", v.Version, "err", err)
			}
			continue
		}
		list = append(list, t)
	}
	ts.published.Store(tmpl.NewRegistry(list))
	return nil
}

// Refresh brings this instance up to date with template changes made through
// any instance: it reloads the published registry and, once that read
// succeeds, drops every cached version (their status may have changed). On a
// database error the old registry and cache stay.
func (ts *TemplateService) Refresh(ctx context.Context) error {
	if err := ts.Reload(ctx); err != nil {
		return err
	}
	ts.gen.Add(1)
	ts.versions.Clear()
	return nil
}

// run calls Refresh every interval until ctx ends; errors go to onErr.
func (ts *TemplateService) run(ctx context.Context, every time.Duration, onErr func(error)) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(every):
		}
		if err := ts.Refresh(ctx); err != nil && ctx.Err() == nil {
			onErr(err)
		}
	}
}

// Invalidate drops a cached version (call after changing its status).
func (ts *TemplateService) Invalidate(slug string, version int) {
	ts.gen.Add(1)
	ts.versions.Delete(fmt.Sprintf("%s@%d", slug, version))
}

// Published returns the current registry of published templates.
func (ts *TemplateService) Published() *tmpl.Registry { return ts.published.Load() }

// Version returns any stored version (documents keep their own version).
func (ts *TemplateService) Version(ctx context.Context, slug string, version int) (*tmpl.Template, error) {
	t, _, err := ts.load(ctx, slug, version)
	return t, err
}

// PublicVersion returns a version only if it has ever been published, so
// drafts never leak to the site.
func (ts *TemplateService) PublicVersion(ctx context.Context, slug string, version int) (*tmpl.Template, error) {
	t, v, err := ts.load(ctx, slug, version)
	if err != nil {
		return nil, err
	}
	if v.PublishedAt == nil {
		return nil, store.ErrNotFound
	}
	return t, nil
}

type cachedVersion struct {
	t *tmpl.Template
	v store.TemplateVersion
}

func (ts *TemplateService) load(ctx context.Context, slug string, version int) (*tmpl.Template, store.TemplateVersion, error) {
	key := fmt.Sprintf("%s@%d", slug, version)
	if c, ok := ts.versions.Load(key); ok {
		cv := c.(cachedVersion)
		// published_at can change from nil to set; re-read it while unset.
		if cv.v.PublishedAt != nil {
			return cv.t, cv.v, nil
		}
	}
	gen := ts.gen.Load()
	v, err := ts.st.GetTemplateVersion(ctx, slug, version)
	if err != nil {
		return nil, v, err
	}
	if ts.afterRead != nil {
		ts.afterRead()
	}
	t, err := parseVersion(v)
	if err != nil {
		ts.log.Error("template version does not parse", "slug", slug, "version", version, "err", err)
		return nil, v, store.ErrNotFound
	}
	// The row may predate an Invalidate or Refresh that ran meanwhile: serve
	// it, but cache it only if none did.
	if ts.gen.Load() == gen {
		ts.versions.Store(key, cachedVersion{t, v})
	}
	return t, v, nil
}
