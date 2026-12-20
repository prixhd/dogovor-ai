package store

import (
	"context"
	"github.com/google/uuid"
	"testing"
	"time"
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
	queue := testQueue(t, s)
	results := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { results <- s.QueueWarnings(ctx, queue) }()
	}
	for i := 0; i < 2; i++ {
		if e := <-results; e != nil {
			t.Fatal(e)
		}
	}
	var n int
	if err = s.DB.QueryRow(ctx, "SELECT count(*) FROM mail_jobs WHERE request_id=$1 AND kind='closing_warning'", other).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	job, err := s.ClaimMail(ctx, queue, time.Minute)
	if err != nil || job.RequestID == nil || *job.RequestID != other {
		t.Fatal(job, err)
	}
	if err = s.FinishMail(ctx, job); err != nil {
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

func TestWarningBatchSkipsExhaustedJobs(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	u := newUser(t, s)
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	q := testQueue(t, s)
	// Isolate all 101 fixtures from background workers in other packages.
	_, err = tx.Exec(ctx, `WITH made AS (
 INSERT INTO lawyer_requests(id,user_id,template_slug,template_version,title,data_enc,edits_enc,complete,status,updated_at)
 SELECT gen_random_uuid(),$1,'fixture',1,'fixture','','',false,'answered',now()-interval '10 years'+i*interval '1 second'
 FROM generate_series(1,101) i RETURNING id)
 INSERT INTO lawyer_messages(request_id,author,text_enc) SELECT id,'staff','' FROM made`, u.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, queueWarningsSQL, q); err != nil {
		t.Fatal(err)
	}
	tag, err := tx.Exec(ctx, "UPDATE mail_jobs SET failed_at=now() WHERE queue=$1", q)
	if err != nil || tag.RowsAffected() != 100 {
		t.Fatal(tag, err)
	}
	if _, err = tx.Exec(ctx, queueWarningsSQL, q); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM mail_jobs j JOIN lawyer_requests r ON j.request_id=r.id
 WHERE r.user_id=$1 AND j.failed_at IS NULL`, u.ID).Scan(&n); err != nil || n != 1 {
		t.Fatal(n, err)
	}
}
