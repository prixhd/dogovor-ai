package store

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/testutil"
)

const passport = "4510 987654"

// rowText renders every column of a row as text, as an attacker with a
// database dump would see it.
func rowText(t *testing.T, s *Store, table string, id uuid.UUID) string {
	t.Helper()
	var txt string
	if err := s.DB.QueryRow(context.Background(), `SELECT row_to_json(x)::text FROM `+table+` x WHERE id = $1`, id).Scan(&txt); err != nil {
		t.Fatal(err)
	}
	return txt
}

func TestPartyDataEncrypted(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	p, err := s.CreateParty(ctx, u.ID, "person", "Иванов И. И.", map[string]string{"passport": passport, "address": "Москва, ул. Тайная, 7"})
	if err != nil {
		t.Fatal(err)
	}
	if txt := rowText(t, s, "parties", p.ID); strings.Contains(txt, "987654") || strings.Contains(txt, "Тайная") {
		t.Fatalf("plaintext in the row: %s", txt)
	}
	got, err := s.GetParty(ctx, u.ID, p.ID)
	if err != nil || got.Data["passport"] != passport {
		t.Fatalf("read back: %+v %v", got, err)
	}
	p, err = s.UpdateParty(ctx, u.ID, p.ID, "person", "Иванов", map[string]string{"passport": "4510 111222"})
	if err != nil || p.Data["passport"] != "4510 111222" {
		t.Fatalf("update: %+v %v", p, err)
	}
	if txt := rowText(t, s, "parties", p.ID); strings.Contains(txt, "111222") {
		t.Fatal("plaintext after update")
	}
	list, err := s.ListParties(ctx, u.ID)
	if err != nil || len(list) != 1 || list[0].Data["passport"] != "4510 111222" {
		t.Fatalf("list: %+v %v", list, err)
	}
}

func TestDocumentContentEncrypted(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	data := json.RawMessage(`{"employee_passport":"` + passport + `"}`)
	edits := json.RawMessage(`{"ops":[{"text":"Паспорт 4510 987654"}]}`)
	d, err := s.CreateDocument(ctx, u.ID, "trudovoy", 1, "Трудовой", data, edits)
	if err != nil {
		t.Fatal(err)
	}
	if txt := rowText(t, s, "documents", d.ID); strings.Contains(txt, "987654") {
		t.Fatalf("plaintext in the row: %s", txt)
	}
	got, err := s.GetDocument(ctx, u.ID, d.ID)
	if err != nil || !strings.Contains(string(got.Data), passport) || !strings.Contains(string(got.Edits), "987654") {
		t.Fatalf("read back: %s %s %v", got.Data, got.Edits, err)
	}
	title := "Новый"
	got, err = s.UpdateDocument(ctx, u.ID, d.ID, &title, nil, json.RawMessage(`{"ops":[]}`))
	if err != nil || !strings.Contains(string(got.Data), passport) || string(got.Edits) != `{"ops":[]}` {
		t.Fatalf("partial update: %s %s %v", got.Data, got.Edits, err)
	}

	body := json.RawMessage(`[{"text":"Арендатор: паспорт 4510 987654"}]`)
	findings := json.RawMessage(`[{"id":"r1","quote":"паспорт 4510 987654"}]`)
	c, err := s.CreateCheckDocument(ctx, u.ID, "Проверка", body, findings)
	if err != nil {
		t.Fatal(err)
	}
	c, err = s.SetCheckDecisions(ctx, u.ID, c.ID, json.RawMessage(`{"r1":"accept 987654"}`), json.RawMessage(`{"ops":[]}`))
	if err != nil {
		t.Fatal(err)
	}
	if txt := rowText(t, s, "documents", c.ID); strings.Contains(txt, "987654") {
		t.Fatalf("plaintext in the check row: %s", txt)
	}
	if !strings.Contains(string(c.Body), "987654") || !strings.Contains(string(c.CheckFindings), "r1") || !strings.Contains(string(c.CheckDecisions), "accept") {
		t.Fatalf("check read back: %s %s %s", c.Body, c.CheckFindings, c.CheckDecisions)
	}
	ai, err := s.CreateAIDocument(ctx, u.ID, "Документ ИИ", body)
	if err != nil || string(ai.Data) != "{}" || string(ai.Edits) != "{}" || ai.CheckFindings != nil {
		t.Fatalf("ai document: %s %s %s %v", ai.Data, ai.Edits, ai.CheckFindings, err)
	}

	list, err := s.ListDocuments(ctx, u.ID)
	if err != nil || len(list) != 3 {
		t.Fatalf("list: %d %v", len(list), err)
	}
	checks := 0
	for _, x := range list {
		if x.Body != nil || x.CheckDecisions != nil {
			t.Fatal("list carries heavy fields")
		}
		if x.CheckFindings != nil {
			checks++
		}
	}
	if checks != 1 {
		t.Fatalf("list marks %d checks", checks)
	}

	dup, err := s.DuplicateDocument(ctx, u.ID, c.ID)
	if err != nil || !strings.Contains(string(dup.Body), "987654") || !strings.Contains(string(dup.CheckDecisions), "accept") {
		t.Fatalf("duplicate: %+v %v", dup, err)
	}
}

func TestCiphertextMovedToAnotherOwnerFails(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	a, b := newUser(t, s), newUser(t, s)
	da, _ := s.CreateDocument(ctx, a.ID, "trudovoy", 1, "A", json.RawMessage(`{"x":"secret"}`), nil)
	db, _ := s.CreateDocument(ctx, b.ID, "trudovoy", 1, "B", json.RawMessage(`{}`), nil)
	if _, err := s.DB.Exec(ctx, `UPDATE documents SET data_enc = (SELECT data_enc FROM documents WHERE id = $1) WHERE id = $2`, da.ID, db.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.GetDocument(ctx, b.ID, db.ID); err == nil {
		t.Fatal("another owner's ciphertext was opened")
	}
}

func TestEncryptLegacyRows(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	pid, did := uuid.New(), uuid.New()
	if _, err := s.DB.Exec(ctx, `INSERT INTO parties (id, owner_id, kind, title, data) VALUES ($1, $2, 'person', 'Старая', $3)`,
		pid, u.ID, `{"passport":"`+passport+`"}`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(ctx, `INSERT INTO documents (id, owner_id, template_slug, template_version, title, data, edits, body, check_findings, check_decisions)
		VALUES ($1, $2, '', 0, 'Старый', $3, '{"ops":[]}', '[{"text":"4510 987654"}]', '[{"id":"r1"}]', '{"r1":"ok"}')`, did, u.ID, `{"passport":"`+passport+`"}`); err != nil {
		t.Fatal(err)
	}
	n, err := s.EncryptLegacy(ctx)
	if err != nil || n < 2 {
		t.Fatalf("encrypt legacy: %d %v", n, err)
	}
	for table, id := range map[string]uuid.UUID{"parties": pid, "documents": did} {
		if txt := rowText(t, s, table, id); strings.Contains(txt, "987654") {
			t.Fatalf("%s: plaintext left: %s", table, txt)
		}
	}
	p, err := s.GetParty(ctx, u.ID, pid)
	if err != nil || p.Data["passport"] != passport {
		t.Fatalf("legacy party: %+v %v", p, err)
	}
	d, err := s.GetDocument(ctx, u.ID, did)
	if err != nil || !strings.Contains(string(d.Data), passport) || !strings.Contains(string(d.Body), "987654") ||
		!strings.Contains(string(d.CheckFindings), "r1") || !strings.Contains(string(d.CheckDecisions), "ok") || !strings.Contains(string(d.Edits), "ops") {
		t.Fatalf("legacy document: %+v %v", d, err)
	}
	if n, err := s.EncryptLegacy(ctx); err != nil || n != 0 {
		t.Fatalf("second pass: %d %v", n, err)
	}
}

func TestStoreWithoutCipherRefusesUserData(t *testing.T) {
	s := New(testutil.DB(t))
	u := newUser(t, s)
	if _, err := s.CreateParty(context.Background(), u.ID, "person", "X", map[string]string{"a": "b"}); err == nil {
		t.Fatal("card saved without a cipher")
	}
}
