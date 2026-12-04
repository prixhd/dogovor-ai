package server

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/dogovor-ai/api/internal/mail"
	"github.com/dogovor-ai/api/internal/store"
)

// Emails go through the mail_jobs table: a request queues what to send to
// whom, senders on every instance claim jobs, build the message (issuing the
// link) and send it. A job survives restarts, a failed send is retried with
// growing pauses, and instances share the queue.
const (
	defaultMailQueue = "main"
	mailSenders      = 8               // per instance: bounds SMTP connections
	mailPoll         = 2 * time.Second // how often idle senders look for jobs queued elsewhere
	mailLease        = 2 * time.Minute // a claimed job is held this long, then comes back
	mailSendTimeout  = time.Minute
)

// mailBackoff is the pause after each failed attempt; after the last one the
// job is given up (mailAttempts sends in total).
var mailBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

var mailAttempts = len(mailBackoff) + 1

var (
	errNoAddress         = errors.New("no address")
	errMailNotConfigured = errors.New("mail not configured")
)

// useMailQueue sets the queue this server queues to and sends from.
func (s *Server) useMailQueue(name string) {
	s.mailQueue = name
	s.mailWake = make(chan struct{}, mailSenders)
}

// enqueueMail queues an email; a failure is logged (the caller's answer does
// not change: a lost email can be asked for again).
func (s *Server) enqueueMail(ctx context.Context, kind string, userID *uuid.UUID) {
	// The insert must not fail because the client went away.
	if err := s.Store.EnqueueMail(context.WithoutCancel(ctx), s.mailQueue, kind, userID); err != nil {
		s.Log.Error("email not queued", "kind", kind, "err", err)
		return
	}
	select { // wake one idle sender here; other instances poll
	case s.mailWake <- struct{}{}:
	default:
	}
}

// RunMail runs the senders until ctx ends, then waits for the sends in
// progress; jobs not yet claimed stay queued.
func (s *Server) RunMail(ctx context.Context) {
	var wg sync.WaitGroup
	for i := 0; i < mailSenders; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for ctx.Err() == nil {
				if s.sendNextMail(ctx) {
					continue
				}
				select {
				case <-ctx.Done():
				case <-s.mailWake:
				case <-time.After(mailPoll):
				}
			}
		}()
	}
	wg.Wait()
}

// sendNextMail claims and handles one due job; false when none is due (or
// ctx has ended). The send itself is not cut short by ctx.
func (s *Server) sendNextMail(ctx context.Context) bool {
	j, err := s.Store.ClaimMail(ctx, s.mailQueue, mailLease)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && ctx.Err() == nil {
			s.Log.Error("email queue", "err", err)
		}
		return false
	}
	sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailSendTimeout)
	defer cancel()
	s.deliver(sctx, j)
	return true
}

func (s *Server) deliver(ctx context.Context, j store.MailJob) {
	m, ok, err := s.buildMail(ctx, j)
	if err == nil && ok {
		err = s.send(ctx, m)
	}
	var res error
	switch {
	case err == nil, errors.Is(err, errNoAddress): // sent, or nothing to send
		res = s.Store.FinishMail(ctx, j.ID)
	case errors.Is(err, errMailNotConfigured):
		res = s.Store.FailMail(ctx, j.ID, "not configured")
	case j.Attempts >= mailAttempts:
		s.Log.Error("email failed", "kind", j.Kind, "attempts", j.Attempts, "reason", mailErrKind(err))
		res = s.Store.FailMail(ctx, j.ID, mailErrKind(err))
	default:
		res = s.Store.RetryMail(ctx, j.ID, mailBackoff[j.Attempts-1], mailErrKind(err))
	}
	if res != nil {
		s.Log.Error("email queue", "err", res) // the lease brings the job back
	}
}

// buildMail makes the message for a job from the user's current record;
// ok is false when the email is not needed any more.
func (s *Server) buildMail(ctx context.Context, j store.MailJob) (mail.Message, bool, error) {
	if j.UserID == nil {
		return mail.Message{}, false, nil // reset for an unknown address
	}
	u, err := s.Store.UserByID(ctx, *j.UserID)
	if errors.Is(err, store.ErrNotFound) {
		return mail.Message{}, false, nil
	} else if err != nil {
		return mail.Message{}, false, err
	}
	if u.BlockedAt != nil {
		return mail.Message{}, false, nil
	}
	var m mail.Message
	switch j.Kind {
	case store.MailVerify:
		if u.EmailVerifiedAt != nil {
			return mail.Message{}, false, nil
		}
		m, err = s.verificationMail(ctx, u)
	case store.MailReset:
		if !s.selfResetAllowed(ctx, u) {
			return mail.Message{}, false, nil
		}
		m, err = s.resetMail(ctx, u)
	case store.MailYandexLinked, store.MailYandexTakeover:
		m = yandexMail(j.Kind, u)
	default:
		return mail.Message{}, false, nil
	}
	return m, err == nil, err
}
