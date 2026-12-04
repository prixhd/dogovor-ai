# Mail queue in Postgres Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** queued emails survive restarts, are retried on SMTP failure and are shared by all API instances.

**Architecture:** table `mail_jobs` holds only kind + user id; `store` claims jobs with a 2-minute lease (`FOR UPDATE SKIP LOCKED`); `server` runs 8 senders per instance that build the message at send time (token issued then), delete on success, back off on failure.

**Tech Stack:** Go 1.27, pgx, goose migrations, existing `mail.Memory` in tests.

**Spec:** `docs/superpowers/specs/2026-12-04-mail-queue-design.md`

## Global Constraints
- Go tests only against `TEST_DATABASE_URL` (contains `test`).
- No addresses, texts or links in the table or logs.
- «Забыли пароль?» answers 204 and runs the same DB queries for known and unknown addresses.
- Comments in English, docs in Russian; update `docs/data-privacy.md`, `docs/decisions.md`, `docs/04-architecture.md`.

## Review Focus
- Two instances never send the same job concurrently; a crashed instance's job is retried after the lease.
- A blocked user or staff without 2FA never gets a reset email (checked at send time).
- Shutdown: no new claims after cancel; a send in progress completes; nothing is lost.
- Test servers sharing one test DB never take each other's jobs (queue name).
- Retry schedule ends in `failed_at`, and failed rows are cleaned after 7 days.

---

### Task 1: store layer
**Files:** create `apps/api/internal/db/migrations/00016_mail_jobs.sql`, `apps/api/internal/store/mail.go`, `apps/api/internal/store/mail_test.go`; modify `apps/api/internal/store/accounts.go` (Cleanup).

**Produces:** `const MailVerify, MailReset, MailYandexLinked, MailYandexTakeover`; `type MailJob struct{ ID int64; Kind string; UserID *uuid.UUID; Attempts int }`; `EnqueueMail(ctx, queue, kind string, userID *uuid.UUID) error`; `ClaimMail(ctx, queue string, lease time.Duration) (MailJob, error)` (ErrNotFound when none due); `FinishMail(ctx, id int64) error`; `RetryMail(ctx, id int64, after time.Duration, errKind string) error`; `FailMail(ctx, id int64, errKind string) error`; `CleanupResult.Mail`.

- [ ] Tests first: enqueue→claim returns kind/user/attempts=1; claimed job not claimable again until lease ends (lease 1 s, sleep); concurrent claimers (20 goroutines, 5 jobs) get each job once; retry → not due until `after`; fail → never claimed; other queue invisible; unknown kind rejected; deleting the user deletes its jobs; Cleanup removes failed rows older than 7 days only.
- [ ] Run → FAIL (undefined); implement; run → PASS.

### Task 2: senders and the three emails
**Files:** modify `apps/api/internal/server/accounts.go`, `auth.go`, `server.go`, `cmd/api/main.go`, `internal/server/helpers_test.go`; rewrite `internal/server/mailqueue_test.go`.

**Produces:** `func (s *Server) enqueueMail(ctx context.Context, kind string, userID *uuid.UUID)`; `func (s *Server) RunMail(ctx context.Context)` (blocks until ctx ends and in-flight sends finish); `Server.mailQueue string` ("main" when empty); constants `mailSenders = 8`, `mailPoll = 2 * time.Second`, `mailLease = 2 * time.Minute`, `mailBackoff = []time.Duration{30s, 2m, 10m, 30m}` (5 attempts).

- [ ] Tests first (server package, real test DB, `mail.Memory` or a failing mailer): burst of 50 → all sent, peak ≤ 8; job enqueued by one Server is sent by another Server on the same queue (restart); failing mailer → job rescheduled with `last_error`, after 5 attempts `failed_at` (drive attempts by calling the claim/send step directly, not by sleeping); unknown-address reset leaves no email and no row; blocked user gets nothing; after ctx cancel no job is claimed and `RunMail` returns after the in-flight send.
- [ ] Existing account tests (register, reset, Yandex link) pass unchanged through the queue.
- [ ] `make test`, `make lint` green; e2e twice.
- [ ] Docs, commit, independent review, fix pass.
