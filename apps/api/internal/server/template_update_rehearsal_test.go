package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

func TestTemplateYAMLUpdateRehearsal(t *testing.T) {
	ts, s := newTestServer(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "rehearsal.yaml")
	seed := func(source string, want int) {
		t.Helper()
		if err := os.WriteFile(path, []byte(source), 0600); err != nil {
			t.Fatal(err)
		}
		if n, err := s.Templates.Seed(t.Context(), dir); err != nil || n != want {
			t.Fatalf("seed: inserted %d, want %d, error %v", n, want, err)
		}
		if err := s.Templates.Reload(t.Context()); err != nil {
			t.Fatal(err)
		}
	}

	slug := "rehearsal-" + uuid.NewString()[:8]
	deleteTemplateAfter(t, s, slug)
	raw, err := os.ReadFile(filepath.Join(repoTemplates, "zaym.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	first := strings.Replace(string(raw), "slug: zaym", "slug: "+slug, 1)
	const revisedTitle = "ДОГОВОР ЗАЙМА (контрольная редакция)"
	revised := strings.Replace(first, "ДОГОВОР ЗАЙМА", revisedTitle, 1)
	if first == string(raw) || revised == first {
		t.Fatal("fixture no longer contains the expected slug or heading")
	}
	seed(first, 1)
	user, admin := newClient(t, ts), newClient(t, ts)
	user.register()
	asRole(t, s, admin, store.RoleAdmin)

	checkExport := func(id string, wantRevised bool) {
		t.Helper()
		response := user.do("GET", "/documents/"+id+"/export?format=docx", nil)
		if response.Code != 200 {
			t.Fatalf("export: %d %s", response.Code, response.Body)
		}
		xml := docxText(t, response.Body)
		if !strings.Contains(xml, "ДОГОВОР ЗАЙМА") || strings.Contains(xml, revisedTitle) != wantRevised {
			t.Fatalf("unexpected heading in DOCX, want revised heading: %t", wantRevised)
		}
	}
	create := func(slug string, wantVersion int) string {
		t.Helper()
		id, version := createDoc(t, user, slug, fixtureFor(t, "zaym"))
		if version != wantVersion {
			t.Fatalf("created with version %d, want %d", version, wantVersion)
		}
		return id
	}

	old := create(slug, 1)
	checkExport(old, false)
	seed(revised, 0)
	if got := sourceOf(t, s, slug, 1); got != first {
		t.Fatal("seeding changed stored version 1")
	}

	endpoint := "/admin/templates/" + slug
	// The Import YAML button submits the file contents to the version endpoint.
	if r := admin.do("POST", endpoint+"/versions", map[string]any{"source": revised, "baseVersion": 1}); r.Code != 201 {
		t.Fatalf("import: %d %s", r.Code, r.Body)
	}
	if v, err := s.Store.GetTemplateVersion(t.Context(), slug, 2); err != nil || v.Status != "draft" || v.Source != revised {
		t.Fatalf("import did not preserve the source as draft version 2: status %q, error %v", v.Status, err)
	}
	if r := user.do("GET", "/templates/"+slug+"?version=2", nil); r.Code != 404 {
		t.Fatalf("draft publicly accessible: %d", r.Code)
	}
	checkExport(create(slug, 1), false)
	if r := admin.do("POST", endpoint+"/publish", map[string]any{"version": 2, "confirmUnreviewed": true}); r.Code != 200 {
		t.Fatalf("publish rehearsal draft: %d %s", r.Code, r.Body)
	}
	checkExport(create(slug, 2), true)
	checkExport(old, false)

	// A slug absent from the database takes the revised file as its first version.
	freshSlug := slug + "-fresh"
	deleteTemplateAfter(t, s, freshSlug)
	seed(strings.Replace(revised, "slug: "+slug, "slug: "+freshSlug, 1), 1)
	checkExport(create(freshSlug, 1), true)
}
