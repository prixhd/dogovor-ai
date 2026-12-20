package store

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Kinds of queued email.
const (
	MailClosingWarning = "closing_warning"
	MailVerify         = "verify"
	MailReset          = "reset"
	MailAccountExists  = "account_exists" // sign-up with a taken address, to its owner
	MailMFAEnroll      = "mfa_enroll"     // the one-time link for a staff member's first 2FA enrolment
	MailYandexLinked   = "yandex_linked"
	MailYandexTakeover = "yandex_takeover"
	MailLawyerReply    = "lawyer_reply"
	MailSupportReply   = "support_reply" // the staff reply, to a guest's email
	MailStaffNotice    = "staff_notice"  // «new request» to the staff address (Telegram fallback)
)

// MailJob is a queued email: what to send and to whom. UserID is nil for a
// reset asked for an unknown address.
type MailJob struct {
	ID     int64
	Kind   string
	UserID *uuid.UUID
	// RequestID: the help request a support_reply or staff_notice is about.
	RequestID *uuid.UUID
	// MessageID: the staff message a support_reply carries.
	MessageID *int64
	Attempts  int
}

// EnqueueMail queues an email of a kind for a user (nil: none).
func (s *Store) EnqueueMail(ctx context.Context, queue, kind string, userID *uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, user_id) VALUES ($1, $2, $3)`, queue, kind, userID)
	return err
}

// EnqueueUserRequestMail queues an email to a user about one of their help
// requests (the "answered" notice): the request id tells its topic.
func (s *Store) EnqueueUserRequestMail(ctx context.Context, queue, kind string, userID, requestID uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, user_id, request_id) VALUES ($1, $2, $3, $4)`, queue, kind, userID, requestID)
	return err
}

// EnqueueRequestMail queues an email about a help request. Only the request
// id is stored: the address and the text are read when the email is built.
func (s *Store) EnqueueRequestMail(ctx context.Context, queue, kind string, requestID uuid.UUID) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, request_id) VALUES ($1, $2, $3)`, queue, kind, requestID)
	return err
}

// EnqueueReplyMail queues the reply to a guest: the request and the exact
// staff message (no address, no text).
func (s *Store) EnqueueReplyMail(ctx context.Context, queue string, requestID uuid.UUID, msgID int64) error {
	_, err := s.DB.Exec(ctx, `INSERT INTO mail_jobs (queue, kind, request_id, message_id) VALUES ($1, $2, $3, $4)`, queue, MailSupportReply, requestID, msgID)
	return err
}

// ClaimMail leases the oldest due job of a queue for lease and counts the
// attempt. SKIP LOCKED lets several senders (and instances) claim at once
// without waiting on or getting the same row; the lease, not a transaction,
// holds the job during the send, so a crashed sender's job comes back when
// it ends. ErrNotFound: nothing is due.
func (s *Store) ClaimMail(ctx context.Context, queue string, lease time.Duration) (MailJob, error) {
	var j MailJob
	err := s.DB.QueryRow(ctx, `UPDATE mail_jobs SET locked_until = now() + $2 * interval '1 millisecond', attempts = attempts + 1
		WHERE id = (SELECT id FROM mail_jobs
			WHERE queue = $1 AND failed_at IS NULL AND run_at <= now() AND (locked_until IS NULL OR locked_until < now())
			ORDER BY run_at, id FOR UPDATE SKIP LOCKED LIMIT 1)
		RETURNING id, kind, user_id, request_id, message_id, attempts`, queue, lease.Milliseconds()).Scan(&j.ID, &j.Kind, &j.UserID, &j.RequestID, &j.MessageID, &j.Attempts)
	if errors.Is(err, pgx.ErrNoRows) {
		return j, ErrNotFound
	}
	return j, err
}

// FinishMail, RetryMail and FailMail write the result of the attempt j
// claimed: a send that outlived its lease finds attempts moved on (another
// worker has the job now) and changes nothing.

// FinishMail removes a job that was sent or is not needed any more.
func (s *Store) FinishMail(ctx context.Context, j MailJob) error {
	if j.Kind == MailClosingWarning {
		// Only the worker which still owns the attempt can start the grace period.
		_, err := s.DB.Exec(ctx, `WITH sent AS (
 DELETE FROM mail_jobs WHERE id=$1 AND attempts=$2 AND kind='closing_warning'
 RETURNING request_id,warning_version)
 UPDATE lawyer_requests SET warned_at=clock_timestamp() FROM sent
 WHERE lawyer_requests.id=sent.request_id AND lawyer_requests.updated_at=sent.warning_version AND `+waiting, j.ID, j.Attempts)
		return err
	}
	return s.DiscardMail(ctx, j)
}

func (s *Store) DiscardMail(ctx context.Context, j MailJob) error {
	_, err := s.DB.Exec(ctx, `DELETE FROM mail_jobs WHERE id = $1 AND attempts = $2`, j.ID, j.Attempts)
	return err
}

// RetryMail releases a job to run again after a pause; errKind names the
// failure without its text (SMTP replies can quote the address).
func (s *Store) RetryMail(ctx context.Context, j MailJob, after time.Duration, errKind string) error {
	_, err := s.DB.Exec(ctx, `UPDATE mail_jobs SET run_at = now() + $2 * interval '1 millisecond', locked_until = NULL, last_error = $3 WHERE id = $1 AND attempts = $4`,
		j.ID, after.Milliseconds(), errKind, j.Attempts)
	return err
}

// FailMail gives up on a job; it stays for 7 days for diagnosis.
func (s *Store) FailMail(ctx context.Context, j MailJob, errKind string) error {
	_, err := s.DB.Exec(ctx, `UPDATE mail_jobs SET failed_at = now(), locked_until = NULL, last_error = $2 WHERE id = $1 AND attempts = $3`, j.ID, errKind, j.Attempts)
	return err
}

// MailQueueHealthy reports an exhausted job or a job overdue for dispatch.
// Future retries are excluded until their scheduled time comes.
func (s *Store) MailQueueHealthy(ctx context.Context, queue string) (bool, error) {
	var healthy bool
	err := s.DB.QueryRow(ctx, `SELECT NOT EXISTS (
		SELECT 1 FROM mail_jobs WHERE queue = $1 AND
		(failed_at IS NOT NULL OR run_at < now() - interval '5 minutes')
	)`, queue).Scan(&healthy)
	return healthy, err
}
