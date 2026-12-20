package server

import (
	"context"
	"errors"
	"net/http"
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
	// mailResultTimeout bounds saving a job's result, apart from the send.
	mailResultTimeout = 5 * time.Second
	// MailShutdownWait is how long the process waits at shutdown for sends
	// in progress (cmd/api); a send and its result must fit in it.
	MailShutdownWait = 20 * time.Second
)

// mailSendTimeout bounds building and sending one email (a variable for tests);
// with the result it fits in MailShutdownWait, so a deploy does not cut a
// delivered email short of its record and send it again.
var mailSendTimeout = 15 * time.Second

// mailBackoff is the pause after each failed attempt; after the last one the
// job is given up (mailAttempts sends in total).
var mailBackoff = []time.Duration{30 * time.Second, 2 * time.Minute, 10 * time.Minute, 30 * time.Minute}

var mailAttempts = len(mailBackoff) + 1

var (
	errObsoleteWarning   = errors.New("obsolete closing warning")
	errNoAddress         = errors.New("no address")
	errMailNotConfigured = errors.New("mail not configured")
	errMailPanic         = errors.New("panic while sending")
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
	s.wakeMail()
}

// wakeMail wakes one idle sender here; other instances poll.
func (s *Server) wakeMail() {
	select {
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
	err = s.buildAndSend(context.WithoutCancel(ctx), j)
	// The result gets its own time: the send may have used all of its own.
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), mailResultTimeout)
	defer cancel()
	s.saveResult(rctx, j, err)
	return true
}

// buildAndSend builds and sends a job's email within mailSendTimeout; a
// panic is turned into a failure, so one bad job cannot take the API down
// again after every lease.
func (s *Server) buildAndSend(ctx context.Context, j store.MailJob) (err error) {
	ctx, cancel := context.WithTimeout(ctx, mailSendTimeout)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = errMailPanic
		}
	}()
	if j.Kind == store.MailClosingWarning {
		if !retentionActive() {
			return errObsoleteWarning
		}
		return s.deliverClosingWarning(ctx, j)
	}
	if j.Kind == store.MailStaffNotice {
		return s.deliverStaffNotice(ctx, j)
	}
	m, ok, err := s.buildMail(ctx, j)
	if err != nil || !ok {
		return err
	}
	return s.send(ctx, m)
}

// saveResult records what happened to a job: done, retry later or given up.
func (s *Server) saveResult(ctx context.Context, j store.MailJob, err error) {
	var res error
	switch {
	case errors.Is(err, errObsoleteWarning):
		res = s.Store.DiscardMail(ctx, j)
	case errors.Is(err, errNoAddress) && j.Kind == store.MailClosingWarning:
		res = s.Store.FailMail(ctx, j, "no address")
	case err == nil, errors.Is(err, errNoAddress): // sent, or nothing to send
		res = s.Store.FinishMail(ctx, j)
	case errors.Is(err, errMailNotConfigured):
		res = s.Store.FailMail(ctx, j, "not configured")
	case j.Attempts >= mailAttempts:
		s.Log.Error("email failed", "kind", j.Kind, "attempts", j.Attempts, "reason", mailErrKind(err))
		res = s.Store.FailMail(ctx, j, mailErrKind(err))
	default:
		res = s.Store.RetryMail(ctx, j, mailBackoff[j.Attempts-1], mailErrKind(err))
	}
	if res != nil {
		s.Log.Error("email queue", "err", res) // the lease brings the job back
	}
}

// buildMail makes the message for a job from the user's current record;
// ok is false when the email is not needed any more.
func (s *Server) buildMail(ctx context.Context, j store.MailJob) (mail.Message, bool, error) {
	// Emails about a request to its address; lawyer_reply goes to the user
	// (its request id only tells the topic).
	if j.RequestID != nil && j.Kind != store.MailLawyerReply {
		return s.requestMail(ctx, j)
	}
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
	case store.MailMFAEnroll:
		if !isStaff(u.Role) {
			return mail.Message{}, false, nil
		}
		m, err = s.mfaEnrolMail(ctx, u)
	case store.MailAccountExists:
		m = s.accountExistsMail(u)
	case store.MailReset:
		if !s.selfResetAllowed(ctx, u) {
			return mail.Message{}, false, nil
		}
		m, err = s.resetMail(ctx, u)
	case store.MailYandexLinked, store.MailYandexTakeover:
		m = yandexMail(j.Kind, u)
	case store.MailLawyerReply:
		topic := store.TopicLawyer // jobs queued before the request id was stored
		if j.RequestID != nil {
			t, err := s.Store.LawyerRequestTopic(ctx, *j.RequestID)
			if errors.Is(err, store.ErrNotFound) {
				return mail.Message{}, false, nil // the request was deleted
			} else if err != nil {
				return mail.Message{}, false, err // retried, never sent as "Юрист ответил"
			}
			topic = t
		}
		m = s.lawyerReplyMail(u, topic)
	default:
		return mail.Message{}, false, nil
	}
	return m, err == nil, err
}

// mailHealth gives the internal monitor only the status of the queue.
func (s *Server) mailHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	w.Header().Set("Cache-Control", "no-store")
	healthy, err := s.Store.MailQueueHealthy(ctx, s.mailQueue)
	if err != nil || !healthy {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
