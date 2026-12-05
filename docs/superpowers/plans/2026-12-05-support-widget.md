# Support and Lawyer Widget Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One pop-up widget replaces every Telegram link on the site: lawyer questions (signed in) and site support (guests too) become requests that staff answer in the admin, with Telegram topic notices (link only) and an email fallback.

**Architecture:** Extend the lawyer-chat request (`lawyer_requests`, ali-edits-10) with a topic (`lawyer`/`support`), a category, an optional owner and an encrypted guest email. The guest reply and the staff fallback email go through the existing mail queue: the job carries a request id and the message is built at send time, so no personal data sits in the queue. The web gets a widget provider mounted in the site and app layouts, shown only when the API says requests are enabled.

**Tech Stack:** Go (chi, pgx, goose), Next.js 15 + TypeScript + Tailwind, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-05-support-widget-design.md`

## Global Constraints

- No `t.me`, `tg://`, `tel:` or `mailto:` link and no «Написать в Telegram» anywhere on the site.
- Telegram notices and the staff email carry only «Новое обращение (юрист|сайт) №<first 8 chars of id>» and the admin link `<AppURL>/admin/lawyer/<id>`; no text, name, email or document data. Same for logs.
- Topic `lawyer` requires a signed-in user; a guest request is topic `support`, has no document and has a valid email.
- Message: required, 10–2000 characters after `cleanMessage`.
- Categories: `lawyer` → `draft` «Составить документ», `review` «Проверить документ», `court` «Судебные документы», `other` «Другое»; `support` → `login` «Не могу войти», `document` «Ошибка в документе», `billing` «Оплата и тарифы», `other` «Другое». Document requests from the constructor use category `document_chat`.
- Guest limits: 5 requests/hour per IP, 3/day per email (counter subject is the SHA-256 hex of the normalized email, never the email).
- Requests work only if `SUPPORT_NOTIFY_CHAT_ID` or `SUPPORT_NOTIFY_EMAIL` is set; otherwise every create endpoint answers 503 and the web hides the widget.
- Config: `SUPPORT_NOTIFY_CHAT_ID`, `SUPPORT_NOTIFY_LAWYER_THREAD`, `SUPPORT_NOTIFY_SITE_THREAD`, `SUPPORT_NOTIFY_EMAIL`; `LAWYER_NOTIFY_CHAT_ID` and `LAWYER_TELEGRAM` are removed (never deployed / replaced).
- Interface copy in Russian, code and comments in English; dark theme tokens from `docs/05-design-system.md`.
- Go tests only against `dogovor_test`.

## Review Focus

- A guest who calls the API directly with `topic: "lawyer"` or a `documentId` → 401 / 400, nothing stored (test in Task 3).
- Telegram send fails (non-200 or network) → a `staff_notice` mail job is queued for that request (test in Task 2).
- The honeypot field `website` is filled → the answer looks like success, but no row, no notice, no counter (test in Task 3).
- A guest email with spaces/upper case is normalized; an invalid one → 400 «Укажите почту для ответа» (test in Task 3).
- An admin answers a guest request → the guest gets the answer text by email, and no `lawyer_reply` job is created for a missing owner (test in Task 3).

---

### Task 1: Store — topics, guests, request mail jobs

**Files:**
- Create: `apps/api/internal/db/migrations/00018_support_requests.sql`
- Modify: `apps/api/internal/store/lawyer.go`, `apps/api/internal/store/mail.go`, `apps/api/internal/store/crypt.go`
- Test: `apps/api/internal/store/lawyer_test.go`, `apps/api/internal/store/mail_test.go`
- Modify: `docs/superpowers/plans/2026-12-05-duty-slip.md` (its migration becomes `00019_duty_requisites.sql`)

**Interfaces:**
- Produces:
  - `const TopicLawyer = "lawyer"; TopicSupport = "support"`
  - `LawyerRequest` gains `Topic string json:"topic"`, `Category string json:"category"`, `GuestEmail string json:"guestEmail,omitempty"` (filled only by `AdminGetLawyerRequest`); `UserID` becomes `*uuid.UUID json:"-"`.
  - `type SupportInput struct{ Owner *uuid.UUID; GuestEmail, Topic, Category, Title, Message string }`
  - `func (s *Store) CreateSupportRequest(ctx context.Context, in SupportInput) (LawyerRequest, error)`
  - `func (s *Store) AdminListLawyerRequests(ctx context.Context, status, topic string) ([]LawyerRequest, error)` (`""` = all)
  - `const MailSupportReply = "support_reply"; MailStaffNotice = "staff_notice"`
  - `MailJob` gains `RequestID *uuid.UUID`
  - `func (s *Store) EnqueueRequestMail(ctx context.Context, kind string, requestID uuid.UUID) error`
  - `func (s *Store) LastStaffMessage(ctx context.Context, requestID uuid.UUID) (string, error)`

Migration 00018: `topic text NOT NULL DEFAULT 'lawyer' CHECK (topic IN ('lawyer','support'))`, `category text NOT NULL DEFAULT 'document_chat'`, `guest_email_enc bytea`, `user_id` drops NOT NULL, `CHECK (user_id IS NOT NULL OR (topic = 'support' AND guest_email_enc IS NOT NULL AND document_id IS NULL))`, `CHECK (topic = 'lawyer' OR document_id IS NULL)`; `mail_jobs` gets `request_id uuid REFERENCES lawyer_requests(id) ON DELETE CASCADE` and kinds `support_reply`, `staff_notice`. Down reverses (delete guest rows and the new job kinds first). A request without a document stores `template_slug ''`, `template_version 0`, sealed `{}` data and edits, `complete true`. Guest rows are sealed with `rowKey{uuid.Nil, id}`; the email under new column constant `colGuestEmail`.

- [ ] **Step 1: Write failing store tests**
  - `TestSupportRequestGuest`: create with `Owner nil, GuestEmail "a@b.test", Topic support, Category login, Message "не могу войти уже час"` → `AdminGetLawyerRequest` returns `GuestEmail == "a@b.test"`, `Topic == "support"`, one user message with that text; `GetLawyerRequest` with any user id → `ErrNotFound`.
  - `TestSupportRequestRules`: `Owner nil` with `Topic lawyer` → error; `Owner nil` with empty email → error (both rejected by the database checks, assert `err != nil` and no row).
  - `TestAdminListByTopic`: one lawyer and one support request → `AdminListLawyerRequests(ctx, "", "support")` returns only the support one; `("", "")` both.
  - `TestRequestMailJob` (mail_test.go): `EnqueueRequestMail(ctx, MailStaffNotice, id)` then `ClaimMail` → `Kind == "staff_notice"`, `RequestID == &id`, `UserID == nil`.
  - `TestLastStaffMessage`: user message, staff «ответ 1», staff «ответ 2» → `"ответ 2"`.
- [ ] **Step 2: Run** `TEST_DATABASE_URL='postgres://dogovor:dogovor@localhost:5432/dogovor_test?sslmode=disable' go test -count=1 ./internal/store -run 'Support|ByTopic|RequestMail|LastStaff'` — Expected: FAIL (undefined).
- [ ] **Step 3: Write the migration and the store code** as in Interfaces. Existing callers of `AdminListLawyerRequests` pass `""` for topic; `CreateLawyerRequest` writes topic `lawyer`, category `document_chat`. Scanning `user_id` into `*uuid.UUID` must keep `GetLawyerRequest`/`ListLawyerRequests` owner-only.
- [ ] **Step 4: Run** the store package fully. Expected: PASS (including the lawyer tests from ali-edits-10).
- [ ] **Step 5: Fix the duty plan's migration number** (00018 → 00019) and commit: `feat(api): support requests and guest email in the store`.

### Task 2: Notices — Telegram topics and the email fallback

**Files:**
- Modify: `apps/api/internal/errtrack/errtrack.go` (+ test), `apps/api/internal/config/config.go`, `apps/api/internal/server/server.go`, `apps/api/internal/server/mailqueue.go`, `apps/api/internal/server/lawyer.go`, `.env.example`
- Create: `apps/api/internal/server/support_notify.go`
- Test: `apps/api/internal/server/support_notify_test.go`, `apps/api/internal/errtrack/errtrack_test.go`

**Interfaces:**
- Consumes: `EnqueueRequestMail`, `MailStaffNotice`, `MailSupportReply`, `LastStaffMessage`, `AdminGetLawyerRequest` (Task 1).
- Produces:
  - `func TelegramThread(token, chatID, threadID, base string, log *slog.Logger) func(text string, onFail func())` — nil when token or chat is empty; sends `message_thread_id` when threadID is set; calls `onFail` on a request error or non-200.
  - Server fields `NotifyLawyer, NotifySupport func(text string, onFail func())` replace `LawyerNotify`.
  - `func (s *Server) notifyStaff(topic string, id uuid.UUID, fresh bool)` — text «Новое обращение (юрист) №xxxx» / «(сайт)» or, when `fresh` is false, «Новое сообщение в обращении №xxxx», plus the admin link; uses the topic's notifier, on nil notifier or `onFail` queues `MailStaffNotice` for `id`.
  - `func (s *Server) supportEnabled() bool` — `SupportNotifyChatID != "" || SupportNotifyEmail != ""`.
  - `buildMail` handles `staff_notice` (to `Cfg.SupportNotifyEmail`, subject «Новое обращение №xxxx», body = the same text; empty address → skip and log `"staff notice: no fallback address"`) and `support_reply` (to the request's guest email, subject «Ответ на ваше обращение», body = `LastStaffMessage` plus a line that a new question is asked through the site's «Помощь»); both before the user lookup.

- [ ] **Step 1: Failing tests**
  - errtrack: `TestTelegramThreadSendsThreadAndReportsFailure` — an httptest server records the form; `message_thread_id == "7"`; a 500 response calls `onFail` once.
  - server: `TestNotifyStaffFallsBackToMail` — `NotifySupport` set to a func that calls `onFail()` → a claimed job has kind `staff_notice` and the request id; `TestNotifyStaffTextHasNoData` — the captured text contains «(сайт)», «№» and `/admin/lawyer/<id>`, not the message text or email; `TestStaffNoticeMail` — with `SupportNotifyEmail "staff@x.test"`, `buildMail` for the job returns that address and a body without the message text; with an empty address returns `ok=false`.
- [ ] **Step 2: Run** `go test -count=1 ./internal/errtrack ./internal/server -run 'TelegramThread|NotifyStaff|StaffNotice'` — Expected: FAIL.
- [ ] **Step 3: Implement** as in Interfaces. Lawyer handlers from ali-edits-10 call `notifyStaff(TopicLawyer, id, true|false)` instead of `lawyerNotify`; their create endpoints answer 503 «Обращения временно не принимаются» when `!supportEnabled()`. Test helper `lawyerServerTS` sets `Cfg.SupportNotifyChatID` and a capturing `NotifyLawyer`. Wiring in `server.go` builds both notifiers from `TelegramBotToken` and the new config values; `.env.example` lists the four variables (empty) and drops `LAWYER_NOTIFY_CHAT_ID`.
- [ ] **Step 4: Run** the full server and errtrack packages. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): staff notices to Telegram topics with an email fallback`.

### Task 3: Support endpoints and admin topic filter

**Files:**
- Create: `apps/api/internal/server/support.go`
- Modify: `apps/api/internal/server/server.go` (routes), `apps/api/internal/server/lawyer_admin.go`
- Test: `apps/api/internal/server/support_test.go`

**Interfaces:**
- Consumes: Tasks 1–2.
- Produces:
  - `GET /support/config` (public) → `{"enabled": bool}`.
  - `POST /support/requests` (public, session optional, same guest handling and CSRF as the AI endpoints in `ai.go`): body `{topic, category, message, email?, website?}`; signed in → 201 `{"request": LawyerRequest}`; guest → 201 `{"sent": true}`.
  - Errors: disabled 503; `lawyer` without a session 401 `login_required` «Войдите, чтобы написать юристу»; unknown topic/category or any `documentId` 400; bad message 400 `bad_message`; guest bad email 400 `bad_email` «Укажите почту для ответа»; limits 429.
  - Title: lawyer «Вопрос юристу: <category label>», support «Поддержка: <category label>».
  - Signed-in limits: lawyer topic shares `lawyer-request` (3/day), support `support-request` 5/day.
  - `GET /admin/lawyer-requests?status=&topic=`; `adminLawyerReply` on a guest request queues `MailSupportReply` (not `MailLawyerReply`).

- [ ] **Step 1: Failing tests** (`support_test.go`)
  - `TestSupportConfig`: disabled server → `{"enabled":false}`; with chat id → true.
  - `TestSupportGuestRequest`: guest posts support/login/«не могу войти уже час»/` A@B.Test ` → 201 `sent`; admin get shows `guestEmail "a@b.test"`, category `login`; one notice captured with «(сайт)».
  - `TestSupportGuestCannotAskLawyer`: guest topic lawyer → 401; guest with `documentId` → 400; no rows.
  - `TestSupportHoneypot`: `website: "x"` → 201 `sent`, zero rows, zero notices.
  - `TestSupportGuestEmail`: `"нет"` → 400 `bad_email`.
  - `TestSupportGuestLimits`: 6th request from one IP within an hour → 429; 4th per email in a day (different IPs via `X-Forwarded-For`) → 429.
  - `TestSupportSignedInLawyer`: signed-in topic lawyer/court → 201 with `request.topic "lawyer"`, listed in `GET /lawyer/requests`.
  - `TestSupportDisabled`: no chat, no email → 503.
  - `TestAdminReplyToGuestMailsText`: admin replies «Попробуйте сбросить пароль» → a `support_reply` job; `buildMail` gives the guest address and a body containing the reply; no `lawyer_reply` job.
  - `TestAdminListTopicFilter`: `?topic=support` returns only support requests.
- [ ] **Step 2: Run** `go test -count=1 ./internal/server -run 'Support|AdminReplyToGuest|AdminListTopic'` — Expected: FAIL.
- [ ] **Step 3: Implement** `support.go` and the admin changes. Email normalization: trim + lower-case, format as in the web's contact check. Honeypot is checked first, before limits.
- [ ] **Step 4: Run** the full Go suite. Expected: PASS.
- [ ] **Step 5: Commit** `feat(api): support requests from guests and users, admin topic filter`.

### Task 4: Web library — config, support client, contacts without links

**Files:**
- Create: `apps/web/src/lib/support.ts`, `apps/web/src/lib/support.test.ts`, `apps/web/src/lib/supportConfig.ts`
- Modify: `apps/web/src/lib/siteInfo.ts` (+ its test), `apps/web/src/lib/lawyer.ts` (types)

**Interfaces:**
- Produces:
  - `type Topic = "lawyer" | "support"`; `categories: Record<Topic, { id: string; label: string }[]>` (exact labels from Global Constraints).
  - `type WidgetStep = "topic" | "category" | "login" | "compose" | "sent" | "thread" | "contacts"`
  - `function widgetStep(s: { topic: Topic | "contacts" | null; category: string | null; signedIn: boolean; requestId: string | null; sentTo: string | null }): WidgetStep`
  - `function messageError(text: string): string | null` — «Напишите хотя бы 10 символов» / «Не длиннее 2000 символов» / null.
  - `async function createSupportRequest(body: { topic: Topic; category: string; message: string; email?: string; website?: string }): Promise<{ request?: LawyerRequest; sent?: true }>`
  - `async function supportEnabled(): Promise<boolean>` (server only; fetches `${API_INTERNAL_URL}/support/config` with `next: { revalidate: 60 }`, false on any error).
  - `Contact` becomes `{ label: string; value: string }`; `lawyerFrom`, `siteLawyer`, `telegram()` are removed.
  - `LawyerRequest` gains `topic`, `category`, `guestEmail?`.

- [ ] **Step 1: Failing tests**
  - `widgetStep`: null topic → `topic`; `contacts` → `contacts`; lawyer without category → `category`; lawyer+category, guest → `login`; support+category, guest → `compose`; `sentTo` set → `sent`; `requestId` set → `thread`.
  - `messageError("коротко")` → «Напишите хотя бы 10 символов»; 2001 chars → «Не длиннее 2000 символов»; 10 chars → null.
  - `contactsFrom`: values for `CONTACT_EMAIL`, `CONTACT_PHONE`, `CONTACT_TELEGRAM` come back as `{label, value}` with no `href` key (`expect(c).not.toHaveProperty("href")`).
- [ ] **Step 2: Run** `npx vitest run src/lib/support.test.ts src/lib/siteInfo.test.ts` — Expected: FAIL.
- [ ] **Step 3: Implement.** Delete the lawyer-link tests that no longer apply.
- [ ] **Step 4: Run** `npx vitest run && npx tsc --noEmit` — Expected: PASS once Task 5 callers compile; if `tsc` fails only on removed `siteLawyer` imports, continue in Task 5 before committing both.
- [ ] **Step 5: Commit** together with Task 5 if needed: `feat(web): support client and contacts without links`.

### Task 5: Widget, copy blocks, pages

**Files:**
- Create: `apps/web/src/components/ui/CopyBlock.tsx`, `apps/web/src/components/support/SupportWidget.tsx`, `apps/web/src/components/support/SupportProvider.tsx`, `apps/web/src/components/support/SupportButton.tsx`, `apps/web/e2e/support-widget.spec.ts`
- Modify: `src/app/(site)/layout.tsx`, `src/app/(app)/layout.tsx`, `src/app/(site)/lawyer/page.tsx`, `src/app/(site)/court/page.tsx`, `src/app/(site)/check/page.tsx`, `src/app/(site)/contacts/page.tsx`, `src/app/sitemap.ts`, `src/app/(app)/c/[slug]/page.tsx`, `src/components/lawyer/LawyerChat.tsx`
- Delete: `src/components/lawyer/LawyerButton.tsx`

**Interfaces:**
- Consumes: Task 4.
- Produces:
  - `<CopyBlock label value />` — a button showing label and value; click → `navigator.clipboard.writeText(value)` and «Скопировано» for 2 s (`aria-live`).
  - `<SupportProvider enabled contacts signedIn>` with `useSupport(): { open(o?: { topic?: Topic | "contacts"; category?: string }): void }`; renders the floating «Помощь» button and `SupportWidget` (role=dialog «Помощь»).
  - `<SupportButton topic? category? variant? className>` — opens the widget; replaces `LawyerButton`.
- Copy: step 1 «С чем помочь?» with «Вопрос юристу» / «Проблема с сайтом» / «Контакты»; lawyer step 2 «Что нужно?»; support step 2 «Что случилось?»; login «Войдите, чтобы написать юристу» + «Войти» (`/login?next=<current path>`); compose label «Опишите вопрос», guest email label «Почта для ответа» with «Ответ придёт на эту почту»; button «Отправить»; sent «Отправлено. Ответ придёт на <почта>»; contacts step shows a `CopyBlock` per contact and «Напишите или позвоните сами»; a back button «Назад» on steps 2–4.
- Layouts call `supportEnabled()`; pages `/lawyer` and `/court` exist when it is true (`notFound()` otherwise) and use `SupportButton topic="lawyer"` (court: `category="court"`); `/check` uses `SupportButton topic="lawyer" category="review"`; `/contacts` lists `CopyBlock`s and a `SupportButton topic="support"` labelled «Написать в поддержку». Sitemap and header use `supportEnabled()` instead of `siteLawyer()`. Page texts drop «Telegram» («Напишите юристу прямо на сайте…»).
- Constructor: `lawyerChat={await supportEnabled()}`; while `LawyerChat` is open the floating button is hidden (`SupportProvider` exposes `setHidden(boolean)`).

- [ ] **Step 1: Failing e2e** (`support-widget.spec.ts`, skip when `/support/config` is disabled):
  - guest: «Помощь» → «Проблема с сайтом» → «Не могу войти» → short text shows «Напишите хотя бы 10 символов»; full text + email → «Отправлено. Ответ придёт на …».
  - guest: «Вопрос юристу» → «Составить документ» → «Войдите, чтобы написать юристу» with a `/login?next=` link.
  - signed in: «Вопрос юристу» → «Судебные документы» → text → «Отправить» → the thread shows the text; the request appears in «Обращения к юристу».
  - contacts: «Контакты» → clicking a block shows «Скопировано» (grant `clipboard-read/write` permissions).
  - no links: on `/`, `/lawyer`, `/court`, `/check`, `/contacts`, `/c/trudovoy-dogovor` — `a[href^="https://t.me"], a[href^="tg:"], a[href^="tel:"], a[href^="mailto:"]` count 0.
- [ ] **Step 2: Run** `npx playwright test e2e/support-widget.spec.ts --workers=1` with the dev server and `SUPPORT_NOTIFY_CHAT_ID` set in the API env — Expected: FAIL.
- [ ] **Step 3: Implement** the components and page changes (`make dev` must pass the new variables; add a dev default note to `.env.example`, not a value in the repo).
- [ ] **Step 4: Run** the new spec, `e2e/lawyer-chat.spec.ts`, `npx vitest run`, `npx tsc --noEmit`, `make lint` — Expected: PASS. Update the lawyer-chat spec's skip check to `/support/config`.
- [ ] **Step 5: Commit** `feat(web): help widget instead of Telegram links`.

### Task 6: Admin topics, docs

**Files:**
- Modify: `apps/web/src/app/(admin)/admin/lawyer/page.tsx`, `apps/web/src/app/(admin)/admin/lawyer/[id]/page.tsx`, `apps/web/src/lib/lawyer.ts` (`adminList(status?, topic?)`), `apps/web/e2e/lawyer-chat.spec.ts`
- Modify: `docs/data-privacy.md`, `docs/decisions.md`, `STATUS.md`, `docs/02-product-spec.md`

**Interfaces:**
- Consumes: Task 3 admin API, Task 4 types.

- [ ] **Step 1: Failing e2e** (extend the admin test in `lawyer-chat.spec.ts`): a guest support request created via the API; admin `/admin/lawyer` → filter «Сайт» shows it with category «Не могу войти»; the card shows «Почта для ответа: …» instead of a document; reply → «Юрист ответил» status.
- [ ] **Step 2: Run** it — Expected: FAIL.
- [ ] **Step 3: Implement** a topic filter group «Юрист / Сайт / Все» next to the status filter, category label tag in the list and card, guest email line in the card; the card shows «Документ не прикреплён» for document-less requests.
- [ ] **Step 4: Docs.**
  - `data-privacy.md`: guest email (purpose: reply; who sees: admin; stored encrypted until the request is deleted); the reply email with text to the guest; the staff email fallback (link only); open questions: guest consent, retention of guest requests (proposal: 1 year after the last message).
  - `decisions.md`: guests may write to support without an account (security-model change approved by the owner on 05.12).
  - `STATUS.md`: one line.
  - Run the full checks (lint, vitest, tsc, Go, e2e twice).
- [ ] **Step 5: Commit** `feat(web): admin topic filter; docs for the help widget`.
