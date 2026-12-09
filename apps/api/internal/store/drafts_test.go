package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestDocumentDrafts(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, other := newUser(t, s), newUser(t, s)

	d, err := s.CreateDraftDocument(ctx, u.ID, "trudovoy", 1, "Трудовой", json.RawMessage(`{"a":1}`), nil)
	if err != nil || !d.Draft {
		t.Fatalf("draft: %+v %v", d, err)
	}
	plain, _ := s.CreateDocument(ctx, u.ID, "trudovoy", 1, "Готовый", nil, nil)
	if plain.Draft {
		t.Fatal("a saved document is marked as a draft")
	}
	list, _ := s.ListDocuments(ctx, u.ID)
	drafts := map[string]bool{}
	for _, x := range list {
		drafts[x.Title] = x.Draft
	}
	if !drafts["Трудовой"] || drafts["Готовый"] {
		t.Fatalf("list draft marks: %v", drafts)
	}

	// Autosave keeps the mark; saving removes it.
	got, err := s.PatchDocument(ctx, u.ID, d.ID, nil, json.RawMessage(`{"a":2}`), nil, nil)
	if err != nil || !got.Draft || string(got.Data) != `{"a":2}` {
		t.Fatalf("autosave: %+v %v", got, err)
	}
	no := false
	if got, err = s.PatchDocument(ctx, u.ID, d.ID, nil, nil, nil, &no); err != nil || got.Draft {
		t.Fatalf("save: %+v %v", got, err)
	}
	if _, err := s.PatchDocument(ctx, other.ID, d.ID, nil, nil, nil, &no); !errors.Is(err, ErrNotFound) {
		t.Fatalf("another user changed the draft: %v", err)
	}
}

// Owner decision 09.12: a draft nobody changed for 30 days is deleted; saved
// documents and drafts under an open lawyer request stay.
func TestCleanupRemovesAbandonedDrafts(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	age := func(id uuid.UUID, days int) {
		t.Helper()
		if _, err := s.DB.Exec(ctx, `UPDATE documents SET updated_at = now() - make_interval(days => $2) WHERE id = $1`, id, days); err != nil {
			t.Fatal(err)
		}
	}
	old, _ := s.CreateDraftDocument(ctx, u.ID, "trudovoy", 1, "Брошенный", nil, nil)
	age(old.ID, 31)
	fresh, _ := s.CreateDraftDocument(ctx, u.ID, "trudovoy", 1, "Свежий", nil, nil)
	age(fresh.ID, 29)
	saved, _ := s.CreateDocument(ctx, u.ID, "trudovoy", 1, "Сохранённый", nil, nil)
	age(saved.ID, 400)
	asked, _ := s.CreateDraftDocument(ctx, u.ID, "trudovoy", 1, "У юриста", nil, nil)
	if _, err := s.CreateLawyerRequest(ctx, u.ID, &asked.ID, "trudovoy", 1, "У юриста", nil, nil, true, ""); err != nil {
		t.Fatal(err)
	}
	age(asked.ID, 60)

	r, err := s.Cleanup(ctx)
	if err != nil || r.Drafts < 1 {
		t.Fatalf("cleanup: %+v %v", r, err)
	}
	if _, err := s.GetDocument(ctx, u.ID, old.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("abandoned draft kept: %v", err)
	}
	for _, d := range []Document{fresh, saved, asked} {
		if _, err := s.GetDocument(ctx, u.ID, d.ID); err != nil {
			t.Errorf("%s removed: %v", d.Title, err)
		}
	}
}
