package server

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func fixtureFor(t *testing.T, slug string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(repoTemplates, "testdata", slug+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(raw, &m)
	return m
}

func createDoc(t *testing.T, c *client, slug string, data map[string]any) (string, int) {
	t.Helper()
	r := c.do("POST", "/documents", map[string]any{"templateSlug": slug, "data": data})
	if r.Code != 201 {
		t.Fatalf("create %s: %d %s", slug, r.Code, r.Body)
	}
	var res struct {
		Document struct {
			ID              string
			TemplateVersion int
		}
	}
	r.JSON(t, &res)
	return res.Document.ID, res.Document.TemplateVersion
}

func docxText(t *testing.T, body string) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader([]byte(body)), int64(len(body)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if f.Name == "word/document.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			return string(b)
		}
	}
	t.Fatal("no document.xml")
	return ""
}

func TestOldDocumentKeepsItsVersion(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	id, v1 := createDoc(t, c, "zaym", fixtureFor(t, "zaym"))
	v2, restore := publishCopy(t, s.Templates, s.Store, "zaym", `text: "ДОГОВОР ЗАЙМА" }`, `text: "ДОГОВОР ЗАЙМА (ред. 2)" }`)
	defer restore()
	var got struct{ Document struct{ TemplateVersion int } }
	c.do("GET", "/documents/"+id, nil).JSON(t, &got)
	if got.Document.TemplateVersion != v1 {
		t.Fatalf("document version changed: %d", got.Document.TemplateVersion)
	}
	r := c.do("GET", "/documents/"+id+"/export?format=docx", nil)
	if r.Code != 200 {
		t.Fatalf("export: %d %s", r.Code, r.Body)
	}
	if text := docxText(t, r.Body); !strings.Contains(text, "ДОГОВОР ЗАЙМА") || strings.Contains(text, "ред. 2") {
		t.Fatal("old document must render in its own version")
	}
	if _, nv := createDoc(t, c, "zaym", fixtureFor(t, "zaym")); nv != v2 {
		t.Fatalf("new document must use the published version %d, got %d", v2, nv)
	}
}

func TestDraftVersionNotPublic(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	raw, _ := os.ReadFile(filepath.Join(repoTemplates, "zaym.yaml"))
	v, err := s.Store.SaveTemplateVersion(context.Background(), "zaym", string(raw), uuid.Nil)
	if err != nil {
		t.Fatal(err)
	}
	q := "?version=" + itoa(v.Version)
	if r := c.do("GET", "/templates/zaym"+q, nil); r.Code != 404 {
		t.Fatalf("draft via GET: %d", r.Code)
	}
	if r := c.do("POST", "/templates/zaym/preview"+q, map[string]any{"data": map[string]any{}, "edits": map[string]any{}}); r.Code != 404 {
		t.Fatalf("draft via preview: %d", r.Code)
	}
	if r := c.do("GET", "/templates/zaym?version=1", nil); r.Code != 200 {
		t.Fatalf("published v1: %d", r.Code)
	}
}

func TestUnpublishedHiddenButDocumentsWork(t *testing.T) {
	ts, s := newTestServer(t)
	ctx := context.Background()
	slug := "dov-" + uuid.NewString()[:8]
	raw, _ := os.ReadFile(filepath.Join(repoTemplates, "doverennost.yaml"))
	if _, err := s.Store.SeedTemplate(ctx, slug, strings.Replace(string(raw), "slug: doverennost", "slug: "+slug, 1), false); err != nil {
		t.Fatal(err)
	}
	_ = s.Templates.Reload(ctx)
	c := newClient(t, ts)
	c.register()
	id, _ := createDoc(t, c, slug, fixtureFor(t, "doverennost"))
	if err := s.Store.UnpublishTemplate(ctx, slug); err != nil {
		t.Fatal(err)
	}
	_ = s.Templates.Reload(ctx)
	if r := c.do("GET", "/templates", nil); strings.Contains(r.Body, slug) {
		t.Fatal("unpublished template listed")
	}
	if r := c.do("GET", "/templates/"+slug, nil); r.Code != 404 {
		t.Fatalf("unpublished template served: %d", r.Code)
	}
	if r := c.do("GET", "/documents/"+id+"/export?format=docx", nil); r.Code != 200 {
		t.Fatalf("export after unpublish: %d %s", r.Code, r.Body)
	}
}

func TestDocumentWithMissingVersion(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	id, _ := createDoc(t, c, "zaym", fixtureFor(t, "zaym"))
	if _, err := s.DB.Exec(context.Background(), `UPDATE documents SET template_version = 999 WHERE id = $1`, id); err != nil {
		t.Fatal(err)
	}
	r := c.do("GET", "/documents/"+id+"/export?format=docx", nil)
	if r.Code != 409 || !strings.Contains(r.Body, "Шаблон документа больше не доступен") {
		t.Fatalf("missing version: %d %s", r.Code, r.Body)
	}
}

func itoa(n int) string { return strconv.Itoa(n) }
