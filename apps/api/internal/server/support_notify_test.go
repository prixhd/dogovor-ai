package server

import (
	"context"
	"strings"
	"testing"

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

func TestNotifyStaffTextHasNoData(t *testing.T) {
	n := &notes{}
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.SupportNotifyChatID = "-100"
		s.NotifySupport = func(text string, _ func()) { n.add(text) }
	})
	_ = ts
	id := guestRequest(t, s, "секретный текст вопроса")
	s.notifyStaff(store.TopicSupport, id, true)
	got := n.all()
	if len(got) != 1 || !strings.Contains(got[0], "(сайт)") || !strings.Contains(got[0], "№"+id.String()[:8]) || !strings.Contains(got[0], "http://app.test/admin/lawyer/"+id.String()) {
		t.Fatalf("notes %q", got)
	}
	if strings.Contains(got[0], "секретный") || strings.Contains(got[0], "guest@") {
		t.Fatalf("data in the notice: %q", got[0])
	}
}

func TestNotifyStaffFallsBackToMail(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) {
		s.Cfg.SupportNotifyChatID = "-100"
		s.Cfg.SupportNotifyEmail = "staff@example.test"
		s.NotifySupport = func(_ string, onFail func()) { onFail() }
	})
	c := newClient(t, ts)
	id := guestRequest(t, s, "вопрос, который не ушёл в Telegram")
	s.notifyStaff(store.TopicSupport, id, true)
	m := waitMailSubject(t, c, "staff@example.test", "Новое обращение №"+id.String()[:8])
	if !strings.Contains(m.Text, "/admin/lawyer/"+id.String()) || strings.Contains(m.Text, "не ушёл") || strings.Contains(m.Text, "guest@") {
		t.Fatalf("staff email: %s", m.Text)
	}
}

func TestNotifyStaffWithoutTelegramUsesMail(t *testing.T) {
	ts, s := newTestServer(t, func(s *Server) { s.Cfg.SupportNotifyEmail = "staff@example.test" })
	c := newClient(t, ts)
	id := guestRequest(t, s, "вопрос без настроенного Telegram")
	s.notifyStaff(store.TopicLawyer, id, false)
	m := waitMailSubject(t, c, "staff@example.test", "Новое обращение №"+id.String()[:8])
	if !strings.Contains(m.Text, "/admin/lawyer/"+id.String()) {
		t.Fatalf("staff email: %s", m.Text)
	}
}

func TestStaffNoticeMail(t *testing.T) {
	_, s := newTestServer(t)
	id := guestRequest(t, s, "вопрос")
	if _, ok, err := s.buildMail(context.Background(), store.MailJob{Kind: store.MailStaffNotice, RequestID: &id}); ok || err != nil {
		t.Fatalf("no fallback address must skip the email: ok=%v err=%v", ok, err)
	}
	if s.supportEnabled() {
		t.Fatal("enabled without settings")
	}
	s.Cfg.SupportNotifyEmail = "staff@example.test"
	if !s.supportEnabled() {
		t.Fatal("email alone enables requests")
	}
}
