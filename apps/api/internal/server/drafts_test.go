package server

import "testing"

// Owner decision 09.12: a signed-in user's questionnaire is autosaved to the
// account as a draft; «Сохранить» or a download clears the mark.
func TestDocumentDraftAutosave(t *testing.T) {
	ts, _ := newTestServer(t)
	c, other := newClient(t, ts), newClient(t, ts)
	c.register()
	other.register()

	r := c.do("POST", "/documents", map[string]any{"templateSlug": "trudovoy-dogovor", "draft": true, "data": map[string]any{}})
	var created struct {
		Document struct {
			ID    string
			Draft bool
		}
	}
	r.JSON(t, &created)
	if r.Code != 201 || !created.Document.Draft {
		t.Fatalf("create draft: %d %+v", r.Code, created)
	}
	id := created.Document.ID

	listDraft := func() map[string]bool {
		var list struct {
			Documents []struct {
				ID    string
				Draft bool
			}
		}
		c.do("GET", "/documents", nil).JSON(t, &list)
		m := map[string]bool{}
		for _, d := range list.Documents {
			m[d.ID] = d.Draft
		}
		return m
	}
	if d, ok := listDraft()[id]; !ok || !d {
		t.Fatalf("list shows no draft mark: %v", listDraft())
	}
	// Autosave (no "draft" field) keeps the mark.
	if r := c.do("PATCH", "/documents/"+id, map[string]any{"title": "Черновик"}); r.Code != 200 {
		t.Fatalf("autosave: %d", r.Code)
	}
	if !listDraft()[id] {
		t.Fatal("autosave cleared the draft mark")
	}
	if r := other.do("PATCH", "/documents/"+id, map[string]any{"draft": false}); r.Code != 404 {
		t.Fatalf("another user saved the draft: %d", r.Code)
	}
	if r := c.do("PATCH", "/documents/"+id, map[string]any{"draft": false}); r.Code != 200 {
		t.Fatalf("save: %d", r.Code)
	}
	if listDraft()[id] {
		t.Fatal("«Сохранить» kept the draft mark")
	}
	// A plain create is not a draft.
	var plain struct{ Document struct{ Draft bool } }
	c.do("POST", "/documents", map[string]any{"templateSlug": "trudovoy-dogovor"}).JSON(t, &plain)
	if plain.Document.Draft {
		t.Fatal("a saved document is a draft")
	}
}
