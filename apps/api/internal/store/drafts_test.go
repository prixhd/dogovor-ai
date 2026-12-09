package store

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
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
