package server

import (
	"context"
	"io"
	"log/slog"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/config"
	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/dogovor-ai/api/internal/testutil"
)

// mailServer is a server with only what the mail queue needs, on its own
// queue; its senders run only when a test starts them.
func mailServer(t *testing.T, m mail.Mailer) *Server {
	t.Helper()
	pool := testutil.DB(t)
	s := &Server{Cfg: config.Config{AppURL: "http://app.test"}, DB: pool, Store: store.New(pool).WithCipher(testutil.DataBox(t)),
		Log: slog.New(slog.NewTextHandler(io.Discard, nil)), Mailer: m}
	s.useMailQueue("test-" + uuid.NewString()[:8])
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), `DELETE FROM mail_jobs WHERE queue = $1`, s.mailQueue) })
	return s
}

func mailUser(t *testing.T, s *Server) store.User {
	t.Helper()
	u, err := s.Store.CreateUser(context.Background(), uuid.NewString()[:8]+"@example.test", "Почта", "hash")
	if err != nil {
		t.Fatal(err)
	}
	return u
}

// runMail starts the senders; the returned stop cancels them and waits.
func runMail(s *Server) (stop func()) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.RunMail(ctx); close(done) }()
	return func() { cancel(); <-done }
}

func queueRows(t *testing.T, s *Server, where string) int {
	t.Helper()
	var n int
	if err := s.DB.QueryRow(context.Background(), `SELECT count(*) FROM mail_jobs WHERE queue = $1 AND `+where, s.mailQueue).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// slowMailer takes a while per email, like a real SMTP server.
type slowMailer struct {
	sent    atomic.Int32
	running atomic.Int32
	peak    atomic.Int32
}

func (m *slowMailer) Send(context.Context, mail.Message) error {
	n := m.running.Add(1)
	for {
		p := m.peak.Load()
		if n <= p || m.peak.CompareAndSwap(p, n) {
			break
		}
	}
	time.Sleep(20 * time.Millisecond)
	m.running.Add(-1)
	m.sent.Add(1)
	return nil
}

// A burst of emails is not dropped: they wait in the queue and go out a few
// at a time.
func TestBurstOfEmailsIsQueuedNotDropped(t *testing.T) {
	m := &slowMailer{}
	s := mailServer(t, m)
	u := mailUser(t, s)
	const n = 50
	for i := 0; i < n; i++ {
		s.enqueueMail(context.Background(), store.MailYandexLinked, &u.ID)
	}
	stop := runMail(s)
	defer stop()
	waitFor(t, "all emails sent", func() bool { return m.sent.Load() == n })
	if p := m.peak.Load(); p > mailSenders {
		t.Fatalf("%d emails were sent at once, want at most %d", p, mailSenders)
	}
	waitFor(t, "sent jobs removed", func() bool { return queueRows(t, s, "true") == 0 })
}

// An email queued by an instance that then stopped is sent by the next one.
func TestQueuedEmailSurvivesRestart(t *testing.T) {
	mem := &mail.Memory{}
	s := mailServer(t, mem)
	u := mailUser(t, s)
	if err := s.Store.EnqueueMail(context.Background(), s.mailQueue, store.MailVerify, &u.ID); err != nil {
		t.Fatal(err)
	}
	stop := runMail(s)
	defer stop()
	waitFor(t, "confirmation email", func() bool {
		m, ok := mem.Last(u.Email)
		return ok && strings.Contains(m.Subject, "Подтвердите") && strings.Contains(m.Text, "http://app.test/verify?token=")
	})
}

type failingMailer struct{ calls atomic.Int32 }

func (m *failingMailer) Send(context.Context, mail.Message) error {
	m.calls.Add(1)
	return &textproto.Error{Code: 451, Msg: "try later, user@example.test"}
}

// A failing SMTP server: the job is retried with growing pauses, then given
// up on; only the kind of error is stored.
func TestFailingMailerRetriesThenGivesUp(t *testing.T) {
	m := &failingMailer{}
	s := mailServer(t, m)
	u := mailUser(t, s)
	ctx := context.Background()
	s.enqueueMail(ctx, store.MailReset, &u.ID)
	for attempt := 1; attempt <= mailAttempts; attempt++ {
		if !s.sendNextMail(ctx) {
			t.Fatalf("attempt %d: nothing claimed", attempt)
		}
		if attempt < mailAttempts {
			if queueRows(t, s, "failed_at IS NULL AND run_at > now() AND last_error = 'smtp 451' AND locked_until IS NULL") != 1 {
				t.Fatalf("attempt %d: job not rescheduled", attempt)
			}
			_, _ = s.DB.Exec(ctx, `UPDATE mail_jobs SET run_at = now() WHERE queue = $1`, s.mailQueue)
		}
	}
	if queueRows(t, s, "failed_at IS NOT NULL AND last_error = 'smtp 451'") != 1 {
		t.Fatal("job not marked failed after the last attempt")
	}
	if s.sendNextMail(ctx) {
		t.Fatal("a failed job was claimed again")
	}
	if got := int(m.calls.Load()); got != mailAttempts {
		t.Fatalf("%d sends, want %d", got, mailAttempts)
	}
}

// Without SMTP the email cannot go out: the job is given up at once instead
// of being retried for half an hour.
func TestMailNotConfiguredFailsAtOnce(t *testing.T) {
	s := mailServer(t, nil)
	u := mailUser(t, s)
	s.enqueueMail(context.Background(), store.MailVerify, &u.ID)
	if !s.sendNextMail(context.Background()) {
		t.Fatal("nothing claimed")
	}
	if queueRows(t, s, "failed_at IS NOT NULL AND attempts = 1") != 1 {
		t.Fatal("job not failed at once")
	}
}

// Jobs whose email is not needed any more are dropped without sending:
// an unknown address, a blocked user, an already confirmed address, staff
// without a second factor asking for a reset.
func TestUnneededEmailsAreDropped(t *testing.T) {
	mem := &mail.Memory{}
	s := mailServer(t, mem)
	ctx := context.Background()
	blocked := mailUser(t, s)
	_, _ = s.DB.Exec(ctx, `UPDATE users SET blocked_at = now() WHERE id = $1`, blocked.ID)
	verified := mailUser(t, s)
	_, _ = s.DB.Exec(ctx, `UPDATE users SET email_verified_at = now() WHERE id = $1`, verified.ID)
	staff := mailUser(t, s)
	_, _ = s.DB.Exec(ctx, `UPDATE users SET role = $2 WHERE id = $1`, staff.ID, store.RoleLawyer)
	s.enqueueMail(ctx, store.MailReset, nil)
	s.enqueueMail(ctx, store.MailReset, &blocked.ID)
	s.enqueueMail(ctx, store.MailVerify, &blocked.ID)
	s.enqueueMail(ctx, store.MailVerify, &verified.ID)
	s.enqueueMail(ctx, store.MailReset, &staff.ID)
	for i := 0; i < 5; i++ {
		if !s.sendNextMail(ctx) {
			t.Fatalf("job %d not claimed", i)
		}
	}
	if len(mem.Sent) != 0 {
		t.Fatalf("sent %d emails, want none", len(mem.Sent))
	}
	if n := queueRows(t, s, "true"); n != 0 {
		t.Fatalf("%d jobs left", n)
	}
}

// blockingMailer holds each send until released.
type blockingMailer struct {
	started atomic.Int32
	sent    atomic.Int32
	release chan struct{}
}

func (m *blockingMailer) Send(context.Context, mail.Message) error {
	m.started.Add(1)
	<-m.release
	m.sent.Add(1)
	return nil
}

// At shutdown the senders take no new jobs, finish the sends in progress and
// leave the rest in the queue for the next start.
func TestStopFinishesSendsAndKeepsTheRest(t *testing.T) {
	m := &blockingMailer{release: make(chan struct{})}
	s := mailServer(t, m)
	u := mailUser(t, s)
	const n = mailSenders + 4
	for i := 0; i < n; i++ {
		s.enqueueMail(context.Background(), store.MailYandexLinked, &u.ID)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { s.RunMail(ctx); close(done) }()
	waitFor(t, "all senders busy", func() bool { return m.started.Load() == mailSenders })
	cancel()
	select {
	case <-done:
		t.Fatal("RunMail returned before the sends in progress finished")
	case <-time.After(100 * time.Millisecond):
	}
	close(m.release)
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("RunMail did not return after the sends finished")
	}
	if got := m.sent.Load(); got != mailSenders {
		t.Fatalf("sent %d, want the %d in progress", got, mailSenders)
	}
	if left := queueRows(t, s, "attempts = 0 AND failed_at IS NULL"); left != n-mailSenders {
		t.Fatalf("%d untouched jobs left, want %d", left, n-mailSenders)
	}
}

// deadlineMailer is accepted by SMTP only at the very end of the send's time.
type deadlineMailer struct{ sent atomic.Int32 }

func (m *deadlineMailer) Send(ctx context.Context, _ mail.Message) error {
	<-ctx.Done()
	m.sent.Add(1)
	return nil
}

// A send that used up its time still records its result: otherwise the job
// would come back after the lease and the email would go out twice.
func TestResultSavedAfterSlowSend(t *testing.T) {
	old := mailSendTimeout
	mailSendTimeout = 200 * time.Millisecond
	t.Cleanup(func() { mailSendTimeout = old })
	m := &deadlineMailer{}
	s := mailServer(t, m)
	u := mailUser(t, s)
	s.enqueueMail(context.Background(), store.MailYandexLinked, &u.ID)
	if !s.sendNextMail(context.Background()) {
		t.Fatal("nothing claimed")
	}
	if m.sent.Load() != 1 {
		t.Fatal("not sent")
	}
	if n := queueRows(t, s, "true"); n != 0 {
		t.Fatalf("sent job still queued (%d rows): it would be sent again", n)
	}
}

type panickingMailer struct{}

func (panickingMailer) Send(context.Context, mail.Message) error { panic("boom") }

// A job that panics must not take the API down (and again after every
// lease): it is retried and given up like any failure.
func TestPanicInSendIsAFailure(t *testing.T) {
	s := mailServer(t, panickingMailer{})
	u := mailUser(t, s)
	s.enqueueMail(context.Background(), store.MailYandexLinked, &u.ID)
	if !s.sendNextMail(context.Background()) {
		t.Fatal("nothing claimed")
	}
	if queueRows(t, s, "failed_at IS NULL AND run_at > now() AND last_error = 'panic' AND locked_until IS NULL") != 1 {
		t.Fatal("panicking job not rescheduled")
	}
}

// At shutdown main waits MailShutdownWait for sends in progress: a send must
// end (and save its result) within it, or a delivered email is sent again.
func TestSendFitsTheShutdownWait(t *testing.T) {
	if mailSendTimeout+mailResultTimeout > MailShutdownWait {
		t.Fatalf("send %v + result %v exceed the shutdown wait %v", mailSendTimeout, mailResultTimeout, MailShutdownWait)
	}
}

// One instance queues, another (same queue, as after a restart or on a
// second server) sends.
func TestAnotherInstanceSendsTheEmail(t *testing.T) {
	mem := &mail.Memory{}
	first := mailServer(t, &mail.Memory{})
	u := mailUser(t, first)
	first.enqueueMail(context.Background(), store.MailVerify, &u.ID)
	second := &Server{Cfg: first.Cfg, DB: first.DB, Store: first.Store, Log: first.Log, Mailer: mem}
	second.useMailQueue(first.mailQueue)
	stop := runMail(second)
	defer stop()
	waitFor(t, "email from the second instance", func() bool { _, ok := mem.Last(u.Email); return ok })
}
