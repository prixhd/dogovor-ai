package server

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestDocumentHistorySearchesPastLegacyLimit(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	u, err := s.Store.UserByEmail(t.Context(), c.register())
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 501; i++ {
		title := fmt.Sprintf("Анкета %03d", i)
		if i == 0 {
			title = "Старая анкета Вектор"
		}
		if _, err := s.Store.CreateDocument(t.Context(), u.ID, "trudovoy-dogovor", 1, title, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	type result struct {
		Documents []struct{ Title string }
		Recent    []struct{ Title string }
		Total     int
	}
	check := func(path string, total, length int, first string) {
		t.Helper()
		var out result
		r := c.do("GET", path, nil)
		if r.Code != 200 {
			t.Fatalf("%s: %d %s", path, r.Code, r.Body)
		}
		r.JSON(t, &out)
		if out.Total != total || len(out.Documents) != length || out.Documents[0].Title != first || len(out.Recent) != 4 {
			t.Fatalf("%s: %+v", path, out)
		}
	}
	check("/documents?page=1", 501, 25, "Анкета 500")
	check("/documents?page=21", 501, 1, "Старая анкета Вектор")
	check("/documents?page=1&sort=oldest", 501, 25, "Старая анкета Вектор")
	check("/documents?page=1&q=%D0%B2%D0%B5%D0%BA%D1%82%D0%BE%D1%80", 1, 1, "Старая анкета Вектор")
	other := newClient(t, ts)
	other.register()
	if got := other.do("GET", "/documents?page=1", nil); !strings.Contains(got.Body, `"total":0`) {
		t.Fatalf("another user saw this history: %s", got.Body)
	}
}

func TestPilotTracksFirstCompletionAndOneExport(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	c.register()
	stats := func() (int64, int64, int64, int64) {
		t.Helper()
		st, err := s.Store.PilotStats(t.Context(), 7)
		if err != nil {
			t.Fatal(err)
		}
		return st.Questionnaires, st.Completed, st.Exported, st.FromAI
	}
	started, completed, exported, fromAI := stats()
	var out struct{ Document struct{ ID string } }
	r := c.do("POST", "/documents", map[string]any{
		"templateSlug": "akt-priema-peredachi", "draft": true, "fromAI": true,
	})
	if r.Code != 201 {
		t.Fatalf("start questionnaire: %d %s", r.Code, r.Body)
	}
	r.JSON(t, &out)
	path := "/documents/" + out.Document.ID
	save := func(data map[string]string) {
		t.Helper()
		if r := c.do("PATCH", path, map[string]any{"draft": false, "data": data}); r.Code != 200 {
			t.Fatalf("save: %d %s", r.Code, r.Body)
		}
	}
	save(map[string]string{"city": "Москва"})
	a, b, d, f := stats()
	if a != started+1 || b != completed || d != exported || f != fromAI+1 {
		t.Fatalf("incomplete draft counted incorrectly: %d %d %d %d", a, b, d, f)
	}
	valid := map[string]string{
		"city": "Москва", "date": "2026-12-10", "contract": "Договор № 1",
		"sender.name": "ООО Вектор", "sender.signer": "Иванов", "sender.role": "Арендодатель",
		"receiver.name": "ООО Макет", "receiver.signer": "Петров", "receiver.role": "Арендатор", "items": "Два ключа",
	}
	save(valid)
	for i := 0; i < 2; i++ {
		if r := c.do("GET", path+"/export?format=docx", nil); r.Code != 200 {
			t.Fatalf("export %d: %d", i, r.Code)
		}
	}
	save(valid)
	var ready, firstExport time.Time
	if err := s.DB.QueryRow(t.Context(), `SELECT pilot_ready_at,pilot_exported_at FROM documents WHERE id=$1`, out.Document.ID).Scan(&ready, &firstExport); err != nil {
		t.Fatal(err)
	}
	if ready.After(firstExport) {
		t.Fatal("resaving changed the recorded completion time")
	}
	a, b, d, f = stats()
	if a != started+1 || b != completed+1 || d != exported+1 || f != fromAI+1 {
		t.Fatalf("completed questionnaire counted incorrectly: %d %d %d %d", a, b, d, f)
	}
}
