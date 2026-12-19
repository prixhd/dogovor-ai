package store

import (
	"context"
	"github.com/google/uuid"
	"testing"
)

func TestRetentionPreviewApply(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	id, err := s.SaveAITurn(ctx, u.ID, nil, "chat", "test", nil, AITurn{Question: "a", Answer: "b"})
	if err != nil {
		t.Fatal(err)
	}
	exec("UPDATE ai_conversations SET updated_at=now()-interval '91 days' WHERE id=$1", id)
	exec("UPDATE users SET history_days=0 WHERE id=$1", u.ID)
	if got, err := s.SaveAITurn(ctx, u.ID, nil, "chat", "test", nil, AITurn{}); err != nil || got != uuid.Nil {
		t.Fatal(got, err)
	}
	for _, apply := range []bool{false, true, true} {
		if _, err := s.Retention(ctx, apply); err != nil {
			t.Fatal(err)
		}
		n, err := s.CountConversations(ctx, u.ID)
		if err != nil || (n == 0) != apply {
			t.Fatal(n, err)
		}
	}
	var n int
	if err := s.DB.QueryRow(ctx, "SELECT count(*) FROM deletion_ledger WHERE target_id=$1", id).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
func TestGuestErasureAndRequestTTL(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	email := uniqueEmail()
	create := func(address string) uuid.UUID {
		r, e := s.CreateSupportRequest(ctx, SupportInput{Topic: TopicSupport, Category: "other", Title: "test", Message: "example", GuestEmail: address})
		if e != nil {
			t.Fatal(e)
		}
		return r.ID
	}
	id, other := create(email), create(uniqueEmail())
	token, err := s.ErasureToken(ctx, email)
	if err != nil {
		t.Fatal(err)
	}
	later := create(email)
	if err = s.EraseGuest(ctx, token); err != nil {
		t.Fatal(err)
	}
	if s.EraseGuest(ctx, token) == nil {
		t.Fatal("token reused")
	}
	exists := func(id uuid.UUID, want bool) {
		var got bool
		if e := s.DB.QueryRow(ctx, "SELECT EXISTS(SELECT 1 FROM lawyer_requests WHERE id=$1)", id).Scan(&got); e != nil || got != want {
			t.Fatal(id, got, e)
		}
	}
	exists(id, false)
	exists(other, true)
	exists(later, true)
	if _, err = s.AddStaffMessage(ctx, other, nil, "test"); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE lawyer_requests SET status='answered',updated_at=now()-interval '31 days' WHERE id=$1", other); err != nil {
		t.Fatal(err)
	}
	if err = s.WarnWaiting(ctx, func(string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE lawyer_requests SET warned_at=now()-interval '8 days' WHERE id=$1 AND warned_at IS NOT NULL", other); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Retention(ctx, true); err != nil {
		t.Fatal(err)
	}
	if _, err = s.DB.Exec(ctx, "UPDATE lawyer_requests SET updated_at=now()-interval '31 days' WHERE id=$1", other); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Retention(ctx, true); err != nil {
		t.Fatal(err)
	}
	exists(other, false)
	exists(later, true)
}
func TestLinkedDocumentErasure(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u, b := newUser(t, s), newUser(t, s)
	d, e := s.CreateDraftDocument(ctx, u.ID, "trudovoy", 1, "test", nil, nil)
	if e != nil {
		t.Fatal(e)
	}
	r, e := s.CreateLawyerRequest(ctx, u.ID, &d.ID, d.TemplateSlug, 1, d.Title, nil, nil, false, "test")
	if e != nil {
		t.Fatal(e)
	}
	if s.RemoveDocument(ctx, b.ID, d.ID, true) == nil {
		t.Fatal("foreign deletion")
	}
	if e = s.ClearDrafts(ctx, u.ID); e != nil {
		t.Fatal(e)
	}
	if e = s.RemoveDocument(ctx, u.ID, d.ID, true); e != nil {
		t.Fatal(e)
	}
	if _, _, e = s.GetLawyerRequest(ctx, u.ID, r.ID); e == nil {
		t.Fatal("snapshot retained")
	}
}
func TestRetentionCheckAndSupport(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	u := newUser(t, s)
	for _, keep := range []bool{false, true} {
		d, e := s.CreateCheckDocument(ctx, u.ID, "test", []byte("[]"), []byte("[]"))
		if e != nil {
			t.Fatal(e)
		}
		if _, e = s.DB.Exec(ctx, "UPDATE documents SET permanent=$2,updated_at=now()-interval '91 days' WHERE id=$1", d.ID, keep); e != nil {
			t.Fatal(e)
		}
		if _, e = s.Retention(ctx, true); e != nil {
			t.Fatal(e)
		}
		if _, e = s.GetDocument(ctx, u.ID, d.ID); (e == nil) != keep {
			t.Fatal(keep, e)
		}
	}
	for topic, days := range map[string]int{TopicLawyer: 180, TopicSupport: 90} {
		r, e := s.CreateSupportRequest(ctx, SupportInput{Owner: &u.ID, Topic: topic, Category: "other", Title: "test", Message: "example"})
		if e != nil {
			t.Fatal(e)
		}
		for _, age := range []int{days - 1, days + 1} {
			if _, e = s.DB.Exec(ctx, "UPDATE lawyer_requests SET status='closed',updated_at=now()-make_interval(days=>$2) WHERE id=$1", r.ID, age); e != nil {
				t.Fatal(e)
			}
			if _, e = s.Retention(ctx, true); e != nil {
				t.Fatal(e)
			}
			if _, _, e = s.GetLawyerRequest(ctx, u.ID, r.ID); (e == nil) != (age < days) {
				t.Fatal(topic, age, e)
			}
		}
	}
}
