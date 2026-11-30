package server

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/dogovor-ai/api/internal/mail"
)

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

// A burst of registrations must not lose confirmation emails: they wait in
// the queue and go out a few at a time.
func TestBurstOfEmailsIsQueuedNotDropped(t *testing.T) {
	m := &slowMailer{}
	s := &Server{Mailer: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	const n = 50
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			s.sendLater(func(context.Context) (mail.Message, bool) {
				return mail.Message{To: "user@example.test", Subject: "s", Text: "t"}, true
			})
		}()
	}
	wg.Wait()
	s.WaitBackground(10 * time.Second)
	if got := m.sent.Load(); got != n {
		t.Fatalf("sent %d of %d emails", got, n)
	}
	if p := m.peak.Load(); p > mailSenders {
		t.Fatalf("%d emails were sent at once, want at most %d", p, mailSenders)
	}
}

// At shutdown, emails already queued still go out; an email asked for after
// the queue is closed is dropped (logged) without a panic, and the senders stop.
func TestCloseMailSendsQueuedAndRefusesNew(t *testing.T) {
	m := &slowMailer{}
	s := &Server{Mailer: m, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	msg := func(context.Context) (mail.Message, bool) {
		return mail.Message{To: "user@example.test", Subject: "s", Text: "t"}, true
	}
	for i := 0; i < 20; i++ {
		s.sendLater(msg)
	}
	s.CloseMail()
	s.sendLater(msg) // after close: must not panic
	s.WaitBackground(10 * time.Second)
	if got := m.sent.Load(); got != 20 {
		t.Fatalf("sent %d, want the 20 queued before close", got)
	}
	s.CloseMail() // twice is fine
}
