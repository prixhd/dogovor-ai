package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestLawyerRequestRoundTrip(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	data := json.RawMessage(`{"seller.name":"Иванов Пётр"}`)
	edits := json.RawMessage(`{"replaced":{"p-1":"текст"}}`)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "kuplya-prodazha", 2, "Договор купли-продажи", data, edits, true, "Проверьте п. 3")
	if err != nil {
		t.Fatal(err)
	}
	got, msgs, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Data) != string(data) || string(got.Edits) != string(edits) || got.Status != LawyerNew || !got.Complete || got.TemplateVersion != 2 {
		t.Fatalf("got %+v", got)
	}
	if len(msgs) != 1 || msgs[0].Author != "user" || msgs[0].Text != "Проверьте п. 3" {
		t.Fatalf("messages %+v", msgs)
	}
	var raw, rawMsg []byte
	_ = s.DB.QueryRow(ctx, `SELECT data_enc FROM lawyer_requests WHERE id = $1`, r.ID).Scan(&raw)
	_ = s.DB.QueryRow(ctx, `SELECT text_enc FROM lawyer_messages WHERE request_id = $1`, r.ID).Scan(&rawMsg)
	if bytes.Contains(raw, []byte("Иванов")) || bytes.Contains(rawMsg, []byte("Проверьте")) {
		t.Fatal("stored in plain text")
	}
}

func TestLawyerRequestWithoutFirstMessage(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, false, "")
	if err != nil {
		t.Fatal(err)
	}
	_, msgs, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil || len(msgs) != 0 {
		t.Fatalf("msgs %v err %v", msgs, err)
	}
}

func TestLawyerRequestOwnerOnly(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, other := newUser(t, s), newUser(t, s)
	r, err := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetLawyerRequest(ctx, other.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("get by other: %v", err)
	}
	if err := s.DeleteLawyerRequest(ctx, other.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete by other: %v", err)
	}
	if err := s.DeleteLawyerRequest(ctx, u.ID, r.ID); err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.GetLawyerRequest(ctx, u.ID, r.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
}

func TestLawyerOneOpenPerDocument(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, err := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	first, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	var open OpenRequestError
	if !errors.Is(err, ErrLawyerOpenExists) || !errors.As(err, &open) || open.ID != first.ID {
		t.Fatalf("second open request: %v", err)
	}
	if id, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); err != nil || id != first.ID {
		t.Fatalf("open for doc %v %v", id, err)
	}
	if err := s.SetLawyerStatus(ctx, first.ID, LawyerClosed); err != nil {
		t.Fatal(err)
	}
	if _, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("closed is not open: %v", err)
	}
	if _, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, ""); err != nil {
		t.Fatalf("after close: %v", err)
	}
}

func TestLawyerMessageStatus(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, staff := newUser(t, s), newUser(t, s)
	r, _ := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "")
	prev, err := s.AddLawyerMessage(ctx, r.ID, "staff", &staff.ID, "Ответ")
	if err != nil || prev != LawyerNew {
		t.Fatalf("staff: %q %v", prev, err)
	}
	got, _, _ := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if got.Status != LawyerAnswered {
		t.Fatalf("status %q", got.Status)
	}
	prev, err = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё вопрос")
	if err != nil || prev != LawyerAnswered {
		t.Fatalf("user: %q %v", prev, err)
	}
	got, msgs, _ := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if got.Status != LawyerNew || len(msgs) != 2 || msgs[0].Text != "Ответ" || msgs[1].Author != "user" {
		t.Fatalf("status %q msgs %+v", got.Status, msgs)
	}
}

func TestLawyerDocumentDeleteKeepsRequest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, _ := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	r, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteDocument(ctx, u.ID, doc.ID); err != nil {
		t.Fatal(err)
	}
	got, _, err := s.GetLawyerRequest(ctx, u.ID, r.ID)
	if err != nil || got.DocumentID != nil {
		t.Fatalf("got %+v %v", got, err)
	}
}

func TestAdminListLawyerUnread(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, staff := newUser(t, s), newUser(t, s)
	r, _ := s.CreateLawyerRequest(ctx, u.ID, nil, "x", 1, "Д", nil, nil, true, "Вопрос")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "staff", &staff.ID, "Ответ")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё 1")
	_, _ = s.AddLawyerMessage(ctx, r.ID, "user", nil, "Ещё 2")
	list, err := s.AdminListLawyerRequests(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	var found *LawyerRequest
	for i := range list {
		if list[i].ID == r.ID {
			found = &list[i]
		}
	}
	if found == nil || found.Unread != 2 || found.Data != nil {
		t.Fatalf("found %+v", found)
	}
	answered, _ := s.AdminListLawyerRequests(ctx, LawyerAnswered)
	for _, x := range answered {
		if x.ID == r.ID {
			t.Fatal("status filter")
		}
	}
	full, msgs, err := s.AdminGetLawyerRequest(ctx, r.ID)
	if err != nil || len(msgs) != 4 || full.UserID != u.ID {
		t.Fatalf("admin get %v %d", err, len(msgs))
	}
}

// A closed request comes back to life (a message or an admin) while the same
// document already has a newer open request: the old one lets go of the
// document instead of breaking the one-open rule.
func TestLawyerReopenClosedDetachesDocument(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	doc, err := s.CreateDocument(ctx, u.ID, "x", 1, "Д", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	reopen := map[string]func(id uuid.UUID) error{
		"user message": func(id uuid.UUID) error {
			_, err := s.AddLawyerMessage(ctx, id, "user", nil, "ещё вопрос")
			return err
		},
		"staff message": func(id uuid.UUID) error {
			_, err := s.AddLawyerMessage(ctx, id, "staff", &u.ID, "ответ")
			return err
		},
		"admin status": func(id uuid.UUID) error { return s.SetLawyerStatus(ctx, id, LawyerNew) },
	}
	for name, do := range reopen {
		old, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
		if err != nil {
			t.Fatalf("%s: create old: %v", name, err)
		}
		if err := s.SetLawyerStatus(ctx, old.ID, LawyerClosed); err != nil {
			t.Fatal(err)
		}
		fresh, err := s.CreateLawyerRequest(ctx, u.ID, &doc.ID, "x", 1, "Д", nil, nil, true, "")
		if err != nil {
			t.Fatalf("%s: create fresh: %v", name, err)
		}
		if err := do(old.ID); err != nil {
			t.Fatalf("%s: reopen: %v", name, err)
		}
		got, _, err := s.GetLawyerRequest(ctx, u.ID, old.ID)
		if err != nil || got.DocumentID != nil || got.Status == LawyerClosed {
			t.Fatalf("%s: old request %+v %v", name, got, err)
		}
		if id, err := s.OpenLawyerRequestForDoc(ctx, u.ID, doc.ID); err != nil || id != fresh.ID {
			t.Fatalf("%s: open for doc %v %v", name, id, err)
		}
		if err := s.SetLawyerStatus(ctx, fresh.ID, LawyerClosed); err != nil {
			t.Fatal(err)
		}
	}
}
