package server

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
	"github.com/google/uuid"
)

// guestRequest stores a guest support request straight in the store.
func guestRequest(t *testing.T, s *Server, msg string) uuid.UUID {
	t.Helper()
	r, err := s.Store.CreateSupportRequest(context.Background(), store.SupportInput{GuestEmail: "guest@example.test", Topic: store.TopicSupport, Category: "login", Title: "Поддержка: Не могу войти", Message: msg})
	if err != nil {
		t.Fatal(err)
	}
	return r.ID
}

func waitNotices(t *testing.T, n *notes, count int) []string {
	t.Helper()
	until := time.Now().Add(4 * time.Second)
	for {
		got := n.all()
		if len(got) >= count || time.Now().After(until) {
			return got
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func enqueueTestNotice(t *testing.T, s *Server, id uuid.UUID) {
	t.Helper()
	if err := s.Store.EnqueueRequestMail(t.Context(), s.mailQueue, store.MailStaffNotice, id); err != nil {
		t.Fatal(err)
	}
	s.wakeMail()
}

func TestNotifyStaffTextHasNoData(t *testing.T) {
	n := &notes{}
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.TelegramBotToken, s.Cfg.SupportNotifyChatID = "1:T", "-100"
		s.NotifySupport = func(_ context.Context, text string) error { n.add(text); return nil }
	})
	_ = ts
	id := guestRequest(t, s, "секретный текст вопроса")
	enqueueTestNotice(t, s, id)
	got := waitNotices(t, n, 1)
	if len(got) != 1 || !strings.Contains(got[0], "(сайт)") || !strings.Contains(got[0], "№"+id.String()[:8]) || !strings.Contains(got[0], "http://app.test/admin/lawyer/"+id.String()) {
		t.Fatalf("notes %q", got)
	}
	if strings.Contains(got[0], "секретный") || strings.Contains(got[0], "guest@") {
		t.Fatalf("data in the notice: %q", got[0])
	}
}

func TestNotifyStaffFallsBackToMail(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.TelegramBotToken, s.Cfg.SupportNotifyChatID = "1:T", "-100"
		s.Cfg.SupportNotifyEmail = "staff@example.test"
		s.NotifySupport = func(context.Context, string) error { return errors.New("telegram unavailable") }
	})
	c := newClient(t, ts)
	id := guestRequest(t, s, "вопрос, который не ушёл в Telegram")
	enqueueTestNotice(t, s, id)
	m := waitMailSubject(t, c, "staff@example.test", "Новое обращение №"+id.String()[:8])
	if !strings.Contains(m.Text, "/admin/lawyer/"+id.String()) || strings.Contains(m.Text, "не ушёл") || strings.Contains(m.Text, "guest@") {
		t.Fatalf("staff email: %s", m.Text)
	}
}

func TestNotifyStaffWithoutTelegramUsesMail(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) { s.Cfg.SupportNotifyEmail = "staff@example.test" })
	c := newClient(t, ts)
	id := guestRequest(t, s, "вопрос без настроенного Telegram")
	enqueueTestNotice(t, s, id)
	m := waitMailSubject(t, c, "staff@example.test", "Новое обращение №"+id.String()[:8])
	if !strings.Contains(m.Text, "/admin/lawyer/"+id.String()) {
		t.Fatalf("staff email: %s", m.Text)
	}
}

func TestStaffNoticeMail(t *testing.T) {
	_, s := newTestServer(t)
	id := guestRequest(t, s, "вопрос")
	if err := s.buildAndSend(context.Background(), store.MailJob{Kind: store.MailStaffNotice, RequestID: &id}); !errors.Is(err, errMailNotConfigured) {
		t.Fatalf("no fallback address must fail the job: %v", err)
	}
	if s.supportEnabled() {
		t.Fatal("enabled without settings")
	}
	s.Cfg.SupportNotifyEmail = "staff@example.test"
	if !s.supportEnabled() {
		t.Fatal("email alone enables requests")
	}
}

// Two quick replies to a guest: each email carries its own reply.
func TestGuestReplyMailUsesItsMessage(t *testing.T) {
	_, s := newTestServer(t)
	id := guestRequest(t, s, "вопрос гостя")
	first, err := s.Store.AddStaffMessage(context.Background(), id, nil, "Первый ответ")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Store.AddStaffMessage(context.Background(), id, nil, "Второй ответ"); err != nil {
		t.Fatal(err)
	}
	m, ok, err := s.buildMail(context.Background(), store.MailJob{Kind: store.MailSupportReply, RequestID: &id, MessageID: &first})
	if err != nil || !ok || m.To != "guest@example.test" || !strings.Contains(m.Text, "Первый ответ") || strings.Contains(m.Text, "Второй") {
		t.Fatalf("ok=%v err=%v %+v", ok, err, m)
	}
}

// Requests are on only when a notice can really reach someone.
func TestSupportEnabledNeedsAWorkingChannel(t *testing.T) {
	_, s := newTestServer(t)
	s.Cfg.SupportNotifyChatID = "-100"
	if s.supportEnabled() {
		t.Fatal("a chat without the bot token notifies nobody")
	}
	s.Cfg.TelegramBotToken = "1:T"
	if !s.supportEnabled() {
		t.Fatal("bot and chat")
	}
	s.Cfg.TelegramBotToken, s.Cfg.SupportNotifyChatID = "", ""
	s.Cfg.SupportNotifyEmail = "staff@example.test"
	if !s.supportEnabled() {
		t.Fatal("email with a mailer")
	}
	s.Mailer = nil
	if s.supportEnabled() {
		t.Fatal("email without a mailer notifies nobody")
	}
}

func TestMailHealthDetectsOverdueAndFailedJobs(t *testing.T) {
	ts, s := newTestServer(t)
	c := newClient(t, ts)
	check := func(want int) {
		t.Helper()
		if got := c.do("GET", "/mailz", nil).Code; got != want {
			t.Fatalf("mail health = %d, want %d", got, want)
		}
	}
	query := func(sql string) {
		t.Helper()
		if _, err := s.DB.Exec(t.Context(), sql, s.mailQueue); err != nil {
			t.Fatal(err)
		}
	}
	check(204)
	query(`INSERT INTO mail_jobs (queue, kind, run_at, locked_until)
		VALUES ($1, 'staff_notice', now() + interval '10 minutes', now() + interval '20 minutes')`)
	check(204)
	query(`UPDATE mail_jobs SET run_at = now() - interval '6 minutes' WHERE queue = $1`)
	check(503)
	query(`UPDATE mail_jobs SET run_at = now(), failed_at = now() WHERE queue = $1`)
	check(503)
}

// Exercise both channels through the same persistent job without sleeping
// through the backoff. No background workers or real transports are involved.
func TestNotifyStaffRecoversAfterBothChannelsFail(t *testing.T) {
	for _, via := range []string{"telegram", "email"} {
		t.Run(via, func(t *testing.T) {
			m := &failingMailer{}
			s := mailServer(t, m)
			s.Cfg.SupportNotifyEmail = "staff@example.test"
			tgCalls := 0
			s.NotifySupport = func(context.Context, string) error {
				tgCalls++
				if via == "telegram" && tgCalls == 2 {
					return nil
				}
				return errors.New("unavailable")
			}
			id := guestRequest(t, s, "private fixture")
			ctx := t.Context()
			if err := s.Store.EnqueueRequestMail(ctx, s.mailQueue, store.MailStaffNotice, id); err != nil {
				t.Fatal(err)
			}
			if !s.sendNextMail(ctx) || s.sendNextMail(ctx) || tgCalls != 1 || m.calls.Load() != 1 || queueRows(t, s, "failed_at IS NULL AND run_at > now() AND locked_until IS NULL") != 1 {
				t.Fatal("failed notice not deferred exactly once")
			}
			if _, err := s.DB.Exec(ctx, "UPDATE mail_jobs SET run_at=now() WHERE queue=$1", s.mailQueue); err != nil {
				t.Fatal(err)
			}
			if via == "email" {
				s.Mailer = &mail.Memory{}
			}
			if !s.sendNextMail(ctx) || s.sendNextMail(ctx) || tgCalls != 2 || queueRows(t, s, "true") != 0 {
				t.Fatal("successful retry must drain the queue")
			}
			if via == "email" {
				msg, ok := s.Mailer.(*mail.Memory).Last(s.Cfg.SupportNotifyEmail)
				if !ok || !strings.Contains(msg.Text, id.String()) || strings.Contains(msg.Text, "private fixture") {
					t.Fatal("wrong fallback message")
				}
			} else if m.calls.Load() != 1 {
				t.Fatal("email retried after Telegram succeeded")
			}
		})
	}
}

func TestClosingWarningRetryAndStale(t *testing.T) {
	t.Setenv("RETENTION_APPLY", "true")
	ctx := t.Context()
	failed := &failingMailer{}
	s := mailServer(t, failed)
	id := guestRequest(t, s, "private fixture")
	if _, err := s.Store.AddStaffMessage(ctx, id, nil, "private reply"); err != nil {
		t.Fatal(err)
	}
	age := func(days int) {
		if _, err := s.DB.Exec(ctx, "UPDATE lawyer_requests SET status='answered', updated_at=now()-make_interval(days=>$2),warned_at=NULL WHERE id=$1", id, days); err != nil {
			t.Fatal(err)
		}
		if err := s.Store.QueueWarnings(ctx, s.mailQueue); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want bool) {
		var warned bool
		if err := s.DB.QueryRow(ctx, "SELECT warned_at IS NOT NULL FROM lawyer_requests WHERE id=$1", id).Scan(&warned); err != nil || warned != want {
			t.Fatal(warned, err)
		}
	}
	age(31)
	if !s.sendNextMail(ctx) || failed.calls.Load() != 1 || queueRows(t, s, "run_at>now()") != 1 {
		t.Fatal("missing retry")
	}
	check(false)
	mem := &mail.Memory{}
	s.Mailer = mem
	if _, err := s.DB.Exec(ctx, "UPDATE mail_jobs SET run_at=now() WHERE queue=$1", s.mailQueue); err != nil {
		t.Fatal(err)
	}
	if !s.sendNextMail(ctx) || s.sendNextMail(ctx) {
		t.Fatal("expected one retry")
	}
	check(true)
	req, _, err := s.Store.AdminGetLawyerRequest(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if msg, ok := mem.Last(req.GuestEmail); !ok || !strings.Contains(msg.Subject, lawyerNo(id)) || strings.Contains(msg.Text, "private") {
		t.Fatal("wrong warning")
	}
	age(32)
	s.Mailer = failed
	if _, err := s.DB.Exec(ctx, "UPDATE lawyer_requests SET updated_at=now() WHERE id=$1", id); err != nil {
		t.Fatal(err)
	}
	if !s.sendNextMail(ctx) || failed.calls.Load() != 1 {
		t.Fatal("obsolete warning sent")
	}
	check(false)
}
