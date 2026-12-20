package store

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// testQueue gives each test its own queue so tests sharing the database
// never see each other's jobs; its rows are removed afterwards.
func testQueue(t *testing.T, s *Store) string {
	t.Helper()
	q := "test-" + uuid.NewString()[:8]
	t.Cleanup(func() { _, _ = s.DB.Exec(context.Background(), `DELETE FROM mail_jobs WHERE queue = $1`, q) })
	return q
}

func TestMailEnqueueAndClaim(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	u, _ := s.CreateUser(ctx, uniqueEmail(), "M", "h")
	if err := s.EnqueueMail(ctx, q, MailVerify, &u.ID); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimMail(ctx, q, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if j.Kind != MailVerify || j.UserID == nil || *j.UserID != u.ID || j.Attempts != 1 {
		t.Fatalf("claimed %+v", j)
	}
	if _, err := s.ClaimMail(ctx, q, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a leased job must not be claimed again: %v", err)
	}
	if err := s.FinishMail(ctx, j); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM mail_jobs WHERE queue = $1`, q).Scan(&n)
	if n != 0 {
		t.Fatalf("finished job left %d rows", n)
	}
}

// An empty reset job (unknown address) has no user.
func TestMailJobWithoutUser(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	if err := s.EnqueueMail(ctx, q, MailReset, nil); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimMail(ctx, q, time.Minute)
	if err != nil || j.UserID != nil || j.Kind != MailReset {
		t.Fatalf("claimed %+v %v", j, err)
	}
}

func TestMailUnknownKindRejected(t *testing.T) {
	s := newStore(t)
	if err := s.EnqueueMail(context.Background(), testQueue(t, s), "newsletter", nil); err == nil {
		t.Fatal("unknown kind accepted")
	}
}

// A sender that crashed mid-send leaves the job leased; after the lease the
// job is claimed again.
func TestMailLeaseExpires(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	_ = s.EnqueueMail(ctx, q, MailReset, nil)
	if _, err := s.ClaimMail(ctx, q, time.Second); err != nil {
		t.Fatal(err)
	}
	time.Sleep(1200 * time.Millisecond)
	j, err := s.ClaimMail(ctx, q, time.Minute)
	if err != nil || j.Attempts != 2 {
		t.Fatalf("after lease: %+v %v", j, err)
	}
}

func TestMailConcurrentClaimsTakeEachJobOnce(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	for i := 0; i < 5; i++ {
		_ = s.EnqueueMail(ctx, q, MailReset, nil)
	}
	var mu sync.Mutex
	seen := map[int64]int{}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				j, err := s.ClaimMail(ctx, q, time.Minute)
				if errors.Is(err, ErrNotFound) {
					return
				}
				if err != nil {
					t.Error(err)
					return
				}
				mu.Lock()
				seen[j.ID]++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if len(seen) != 5 {
		t.Fatalf("claimed %d distinct jobs, want 5", len(seen))
	}
	for id, n := range seen {
		if n != 1 {
			t.Fatalf("job %d claimed %d times", id, n)
		}
	}
}

func TestMailRetryAndFail(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	_ = s.EnqueueMail(ctx, q, MailReset, nil)
	j, _ := s.ClaimMail(ctx, q, time.Minute)
	if err := s.RetryMail(ctx, j, time.Hour, "network"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimMail(ctx, q, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a job retried in an hour must not be due: %v", err)
	}
	var lastErr string
	_ = s.DB.QueryRow(ctx, `SELECT last_error FROM mail_jobs WHERE id = $1`, j.ID).Scan(&lastErr)
	if lastErr != "network" {
		t.Fatalf("last_error %q", lastErr)
	}
	if err := s.RetryMail(ctx, j, 0, "network"); err != nil {
		t.Fatal(err)
	}
	j2, err := s.ClaimMail(ctx, q, time.Minute)
	if err != nil || j2.ID != j.ID || j2.Attempts != 2 {
		t.Fatalf("due again: %+v %v", j2, err)
	}
	if err := s.FailMail(ctx, j2, "smtp 550"); err != nil {
		t.Fatal(err)
	}
	_, _ = s.DB.Exec(ctx, `UPDATE mail_jobs SET run_at = now() - interval '1 hour', locked_until = NULL WHERE id = $1`, j.ID)
	if _, err := s.ClaimMail(ctx, q, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a failed job must never be claimed: %v", err)
	}
}

func TestMailQueuesAreSeparate(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	a, b := testQueue(t, s), testQueue(t, s)
	_ = s.EnqueueMail(ctx, a, MailReset, nil)
	if _, err := s.ClaimMail(ctx, b, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("queue b saw a job of queue a: %v", err)
	}
}

func TestMailJobsGoWithTheUser(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	u, _ := s.CreateUser(ctx, uniqueEmail(), "M", "h")
	_ = s.EnqueueMail(ctx, q, MailVerify, &u.ID)
	if _, err := s.DB.Exec(ctx, `DELETE FROM users WHERE id = $1`, u.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ClaimMail(ctx, q, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatalf("job of a deleted user still there: %v", err)
	}
}

func TestCleanupRemovesOldFailedMail(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	for i := 0; i < 3; i++ {
		_ = s.EnqueueMail(ctx, q, MailReset, nil)
	}
	var ids []int64
	rows, _ := s.DB.Query(ctx, `SELECT id FROM mail_jobs WHERE queue = $1 ORDER BY id`, q)
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	_ = s.FailMail(ctx, MailJob{ID: ids[0]}, "network")
	_, _ = s.DB.Exec(ctx, `UPDATE mail_jobs SET failed_at = now() - interval '8 days' WHERE id = $1`, ids[0])
	_ = s.FailMail(ctx, MailJob{ID: ids[1]}, "network") // failed recently: kept
	if _, err := s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	var left []int64
	rows, _ = s.DB.Query(ctx, `SELECT id FROM mail_jobs WHERE queue = $1 ORDER BY id`, q)
	for rows.Next() {
		var id int64
		_ = rows.Scan(&id)
		left = append(left, id)
	}
	rows.Close()
	if len(left) != 2 || left[0] != ids[1] || left[1] != ids[2] {
		t.Fatalf("after cleanup: %v (had %v)", left, ids)
	}
}

func TestRequestMailJob(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	r, err := s.CreateSupportRequest(ctx, SupportInput{GuestEmail: "q@b.test", Topic: TopicSupport, Category: "other", Title: "П", Message: "вопрос гостя"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnqueueRequestMail(ctx, "request-test", MailStaffNotice, r.ID); err != nil {
		t.Fatal(err)
	}
	j, err := s.ClaimMail(ctx, "request-test", time.Minute)
	if err != nil {
		t.Fatalf("job not found: %v", err)
	}
	_ = s.FinishMail(ctx, j)
	if j.Kind != MailStaffNotice || j.RequestID == nil || *j.RequestID != r.ID || j.UserID != nil {
		t.Fatalf("%+v", j)
	}
}

// A send that outlived its lease writes no result over the job another
// worker has claimed since (attempts moved on): the retry is not deleted.
func TestMailResultOnlyForOwnAttempt(t *testing.T) {
	s := newStore(t)
	ctx := context.Background()
	q := testQueue(t, s)
	_ = s.EnqueueMail(ctx, q, MailReset, nil)
	old, err := s.ClaimMail(ctx, q, time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(20 * time.Millisecond)
	cur, err := s.ClaimMail(ctx, q, time.Minute)
	if err != nil || cur.ID != old.ID || cur.Attempts != old.Attempts+1 {
		t.Fatalf("second claim: %+v %v", cur, err)
	}
	if err := s.FinishMail(ctx, old); err != nil {
		t.Fatal(err)
	}
	if err := s.FailMail(ctx, old, "network"); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM mail_jobs WHERE id = $1 AND failed_at IS NULL`, old.ID).Scan(&n)
	if n != 1 {
		t.Fatal("the stale attempt removed or failed the live one")
	}
	if err := s.FinishMail(ctx, cur); err != nil {
		t.Fatal(err)
	}
	_ = s.DB.QueryRow(ctx, `SELECT count(*) FROM mail_jobs WHERE id = $1`, old.ID).Scan(&n)
	if n != 0 {
		t.Fatal("the live attempt did not finish its job")
	}
}

func TestRestoredMailNeedsReview(t *testing.T) {
	s := newStore(t)
	ctx := t.Context()
	queue := testQueue(t, s)
	_, err := s.DB.Exec(ctx, `INSERT INTO mail_jobs(queue,kind,failed_at,last_error)
 VALUES ($1,'lawyer_reply',now()-interval '10 days','restore_review')`, queue)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Cleanup(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClaimMail(ctx, queue, time.Minute); !errors.Is(err, ErrNotFound) {
		t.Fatal("restored job claimed", err)
	}
	if healthy, err := s.MailQueueHealthy(ctx, queue); err != nil || healthy {
		t.Fatal("restored job disappeared from monitor", err)
	}
}
