package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
)

const secretTitle = "Договор с ООО «Секрет»"

// titleLeaks counts rows of a table whose plain title is not empty, whose
// ciphertext is missing or contains the title text.
func titleLeaks(t *testing.T, s *Store, table string, id uuid.UUID) int {
	t.Helper()
	var n int
	q := `SELECT count(*) FROM ` + table + ` WHERE id = $1 AND (title <> '' OR title_enc IS NULL OR position(convert_to('Секрет', 'UTF8') in title_enc) > 0)`
	if err := s.DB.QueryRow(context.Background(), q, id).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func hasTitle(l []LawyerRequest, id uuid.UUID, title string) bool {
	for _, r := range l {
		if r.ID == id {
			return r.Title == title
		}
	}
	return false
}

func TestTitlesAreEncryptedAtRest(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)

	doc, err := s.CreateDocument(ctx, u.ID, "trudovoy", 1, secretTitle, json.RawMessage(`{}`), nil)
	if err != nil || doc.Title != secretTitle {
		t.Fatalf("create document: %v %+v", err, doc)
	}
	party, err := s.CreateParty(ctx, u.ID, "org", secretTitle, map[string]string{"name": "x"})
	if err != nil || party.Title != secretTitle {
		t.Fatalf("create party: %v %+v", err, party)
	}
	req, err := s.CreateLawyerRequest(ctx, u.ID, nil, "trudovoy", 1, secretTitle, json.RawMessage(`{}`), nil, true, "")
	if err != nil || req.Title != secretTitle {
		t.Fatalf("create lawyer request: %v %+v", err, req)
	}
	guest, err := s.CreateSupportRequest(ctx, SupportInput{GuestEmail: "g@example.com", Topic: "support", Category: "other", Title: secretTitle, Message: "hi"})
	if err != nil || guest.Title != secretTitle {
		t.Fatalf("create guest request: %v %+v", err, guest)
	}
	for table, id := range map[string]uuid.UUID{"documents": doc.ID, "parties": party.ID, "lawyer_requests": req.ID} {
		if n := titleLeaks(t, s, table, id); n != 0 {
			t.Fatalf("%s keeps the title in plain text", table)
		}
	}
	if n := titleLeaks(t, s, "lawyer_requests", guest.ID); n != 0 {
		t.Fatal("guest request keeps the title in plain text")
	}

	// Reads: detail, lists, admin list.
	if d, err := s.GetDocument(ctx, u.ID, doc.ID); err != nil || d.Title != secretTitle {
		t.Fatalf("get document: %v %+v", err, d)
	}
	if l, err := s.ListDocuments(ctx, u.ID); err != nil || len(l) != 1 || l[0].Title != secretTitle {
		t.Fatalf("list documents: %v %+v", err, l)
	}
	if l, err := s.ListParties(ctx, u.ID, 25, 0); err != nil || len(l) != 1 || l[0].Title != secretTitle {
		t.Fatalf("list parties: %v %+v", err, l)
	}
	if l, err := s.ListLawyerRequests(ctx, u.ID); err != nil || len(l) != 1 || l[0].Title != secretTitle {
		t.Fatalf("list requests: %v %+v", err, l)
	}
	if l, err := s.AdminListLawyerRequests(ctx, "", ""); err != nil || !hasTitle(l, req.ID, secretTitle) || !hasTitle(l, guest.ID, secretTitle) {
		t.Fatalf("admin list: %v %+v", err, l)
	}
	if r, _, err := s.AdminGetLawyerRequest(ctx, guest.ID); err != nil || r.Title != secretTitle {
		t.Fatalf("admin get guest: %v %+v", err, r)
	}

	// Updates: a new title is sealed; a nil title keeps the old one.
	nt := "Новый «Секрет»"
	d, err := s.UpdateDocument(ctx, u.ID, doc.ID, &nt, nil, nil)
	if err != nil || d.Title != nt || titleLeaks(t, s, "documents", doc.ID) != 0 {
		t.Fatalf("update title: %v %+v", err, d)
	}
	d, err = s.UpdateDocument(ctx, u.ID, doc.ID, nil, json.RawMessage(`{"a":1}`), nil)
	if err != nil || d.Title != nt || titleLeaks(t, s, "documents", doc.ID) != 0 {
		t.Fatalf("nil title must keep the old one: %v %+v", err, d)
	}
	p, err := s.UpdateParty(ctx, u.ID, party.ID, "org", nt, map[string]string{"name": "y"})
	if err != nil || p.Title != nt || titleLeaks(t, s, "parties", party.ID) != 0 {
		t.Fatalf("update party: %v %+v", err, p)
	}
	dup, err := s.DuplicateDocument(ctx, u.ID, doc.ID)
	if err != nil || dup.Title != nt+" (копия)" {
		t.Fatalf("duplicate: %v %+v", err, dup)
	}

	// A title opens only for its own owner and row.
	other := newUser(t, s)
	if _, err := s.DB.Exec(ctx, `UPDATE documents SET owner_id = $2 WHERE id = $1`, doc.ID, other.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetDocument(ctx, other.ID, doc.ID); err == nil {
		t.Fatal("title of a document moved to another owner still decrypts")
	}
}

func TestEncryptLegacyTitles(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	did, pid, rid, gid, did2 := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	// Rows written before encryption of titles (plain title, no title_enc).
	if _, err := s.DB.Exec(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title) VALUES
		($1, $3, '', 0, $4), ($2, $3, '', 0, $4)`, did, did2, u.ID, secretTitle); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO parties (id, owner_id, kind, title) VALUES ($1, $2, 'person', $3)`, pid, u.ID, secretTitle); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO lawyer_requests (id, user_id, template_slug, template_version, title, complete, data_enc, edits_enc) VALUES ($1, $2, 'x', 1, $3, true, '\x01', '\x01')`, rid, u.ID, secretTitle); err != nil {
		t.Fatal(err)
	}
	guestAddr, sealErr := s.sealJSON(rowKey{uuid.Nil, gid}, colGuestEmail, []byte(`"guest@example.test"`))
	if sealErr != nil {
		t.Fatal(sealErr)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO lawyer_requests (id, user_id, template_slug, template_version, title, complete, topic, category, guest_email_enc, data_enc, edits_enc)
		VALUES ($1, NULL, '', 0, $2, true, 'support', 'other', $3, '\x01', '\x01')`, gid, secretTitle, guestAddr); err != nil {
		t.Fatal(err)
	}

	// Before the move the plain title reads correctly.
	if d, err := s.GetDocument(ctx, u.ID, did); err != nil || d.Title != secretTitle {
		t.Fatalf("legacy document title: %v %+v", err, d)
	}
	if l, err := s.ListLawyerRequests(ctx, u.ID); err != nil || len(l) != 1 || l[0].Title != secretTitle {
		t.Fatalf("legacy request title: %v %+v", err, l)
	}

	// A partial update of one document moves its title too (no mixed row).
	if _, err := s.UpdateDocument(ctx, u.ID, did2, nil, json.RawMessage(`{"a":1}`), nil); err != nil {
		t.Fatal(err)
	}
	if n := titleLeaks(t, s, "documents", did2); n != 0 {
		t.Fatal("partial update left the title in plain text")
	}

	n, err := s.EncryptLegacy(ctx)
	if err != nil || n < 4 {
		t.Fatalf("encrypt legacy: %d %v", n, err)
	}
	for table, id := range map[string]uuid.UUID{"documents": did, "parties": pid, "lawyer_requests": rid} {
		if titleLeaks(t, s, table, id) != 0 {
			t.Fatalf("%s: title not moved", table)
		}
	}
	if titleLeaks(t, s, "lawyer_requests", gid) != 0 {
		t.Fatal("guest request: title not moved")
	}
	if d, err := s.GetDocument(ctx, u.ID, did); err != nil || d.Title != secretTitle {
		t.Fatalf("document after move: %v %+v", err, d)
	}
	if p, err := s.GetParty(ctx, u.ID, pid); err != nil || p.Title != secretTitle {
		t.Fatalf("party after move: %v %+v", err, p)
	}
	if l, err := s.ListLawyerRequests(ctx, u.ID); err != nil || len(l) != 1 || l[0].Title != secretTitle {
		t.Fatalf("request after move: %v %+v", err, l)
	}
	if l, err := s.AdminListLawyerRequests(ctx, "", ""); err != nil || !hasTitle(l, gid, secretTitle) {
		t.Fatalf("guest request after move: %v %+v", err, l)
	}
	if n, err := s.EncryptLegacy(ctx); err != nil || n != 0 {
		t.Fatalf("second pass: %d %v", n, err)
	}
}
