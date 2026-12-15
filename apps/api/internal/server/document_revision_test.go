package server

import (
	"strings"
	"testing"
)

func TestStaleDocumentWriteKeepsLatestRevision(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	var created struct {
		Document struct{ ID, UpdatedAt string }
	}
	r := c.do("POST", "/documents", map[string]any{"templateSlug": "trudovoy-dogovor", "templateVersion": 1})
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	r.JSON(t, &created)
	path := "/documents/" + created.Document.ID
	if r := c.do("PATCH", path, map[string]string{"title": "Новая редакция", "updatedAt": created.Document.UpdatedAt}); r.Code != 200 {
		t.Fatalf("first save: %d %s", r.Code, r.Body)
	}
	if r := c.do("PATCH", path, map[string]string{"title": "Старая редакция", "updatedAt": created.Document.UpdatedAt}); r.Code != 409 {
		t.Fatalf("stale save: %d %s", r.Code, r.Body)
	}
	if r := c.do("GET", path, nil); r.Code != 200 || !strings.Contains(r.Body, "Новая редакция") {
		t.Fatalf("did not preserve the latest version: %d %s", r.Code, r.Body)
	}
}

func TestCreateDocumentPinsPreviouslyPublishedVersion(t *testing.T) {
	ts, s := newTestServer(t)
	slug := testTemplate(t, s.Templates, s.Store, "zaym")
	publishCopy(t, s.Templates, s.Store, slug, "title:", "title: ")
	c := newClient(t, ts)
	c.register()
	r := c.do("POST", "/documents", map[string]any{"templateSlug": slug, "templateVersion": 1})
	if r.Code != 201 {
		t.Fatalf("create from version 1: %d %s", r.Code, r.Body)
	}
	var result struct{ Document struct{ TemplateVersion int } }
	r.JSON(t, &result)
	if result.Document.TemplateVersion != 1 {
		t.Fatalf("saved version %d, want 1", result.Document.TemplateVersion)
	}
	if r := c.do("POST", "/documents", map[string]any{"templateSlug": slug, "templateVersion": 999}); r.Code != 409 {
		t.Fatalf("unknown version: %d %s", r.Code, r.Body)
	}
}
