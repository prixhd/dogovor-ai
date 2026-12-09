package server

import (
	"strings"
	"testing"

	"github.com/dogovor-ai/api/internal/store"
)

type feedbackStats struct {
	AIFeedback struct {
		Up, Down int
		Reasons  map[string]int
		Norms    []struct {
			Ref  string
			Down int
		}
	}
}

func readFeedback(t *testing.T, admin *client) feedbackStats {
	t.Helper()
	var st feedbackStats
	if r := admin.do("GET", "/admin/stats", nil); r.Code != 200 {
		t.Fatalf("stats: %d %s", r.Code, r.Body)
	} else {
		r.JSON(t, &st)
	}
	return st
}

// A rating of an answer is stored without any text or person: the rating, a
// reason from a fixed list and the cited articles known to the norms base.
func TestAIFeedbackIsCountedForAdmins(t *testing.T) {
	ts, s := newTestServer(t)
	admin := newClient(t, ts)
	asRole(t, s, admin, store.RoleAdmin)
	before := readFeedback(t, admin)

	guest := newClient(t, ts)
	for _, body := range []map[string]any{
		{"rating": 1, "citations": []string{"ст. 196 ГК РФ"}},
		{"rating": -1, "reason": "wrong", "citations": []string{"ст. 196 ГК РФ", "ст. 9999 ГК РФ", "Иванов Иван"}},
		{"rating": -1, "reason": "refused"},
	} {
		if r := guest.do("POST", "/ai/feedback", body); r.Code != 204 {
			t.Fatalf("feedback %v: %d %s", body, r.Code, r.Body)
		}
	}
	after := readFeedback(t, admin)
	if after.AIFeedback.Up-before.AIFeedback.Up != 1 || after.AIFeedback.Down-before.AIFeedback.Down != 2 {
		t.Fatalf("counts: %+v → %+v", before.AIFeedback, after.AIFeedback)
	}
	if after.AIFeedback.Reasons["wrong"]-before.AIFeedback.Reasons["wrong"] != 1 || after.AIFeedback.Reasons["refused"]-before.AIFeedback.Reasons["refused"] != 1 {
		t.Fatalf("reasons: %+v", after.AIFeedback.Reasons)
	}
	var found bool
	for _, n := range after.AIFeedback.Norms {
		if strings.Contains(n.Ref, "9999") || strings.Contains(n.Ref, "Иванов") {
			t.Fatalf("unknown citation stored: %+v", n)
		}
		found = found || n.Ref == "ст. 196 ГК РФ"
	}
	if !found {
		t.Fatalf("norm with a negative rating not listed: %+v", after.AIFeedback.Norms)
	}
	// What is stored: no column can hold a person or a text.
	var cols []string
	rows, err := s.DB.Query(t.Context(), `SELECT column_name FROM information_schema.columns WHERE table_name = 'ai_feedback' ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var c string
		_ = rows.Scan(&c)
		cols = append(cols, c)
	}
	if got := strings.Join(cols, ","); got != "created_at,id,norms,rating,reason,task" {
		t.Fatalf("ai_feedback columns: %s", got)
	}
}

func TestAIFeedbackRejectsBadInput(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	for _, body := range []map[string]any{
		{"rating": 0},
		{"rating": 5},
		{"rating": -1, "reason": "spam"},
		{"rating": 1, "task": "draft"},
	} {
		if r := c.do("POST", "/ai/feedback", body); r.Code != 400 {
			t.Fatalf("%v: %d %s", body, r.Code, r.Body)
		}
	}
}

// Ratings are cheap to send, so an address is limited.
func TestAIFeedbackIsRateLimited(t *testing.T) {
	ts, _ := newTestServer(t)
	c := newClient(t, ts)
	last := 0
	for i := 0; i < 40; i++ {
		last = c.do("POST", "/ai/feedback", map[string]any{"rating": 1}).Code
		if last == 429 {
			break
		}
	}
	if last != 429 {
		t.Fatalf("no limit: %d", last)
	}
}
