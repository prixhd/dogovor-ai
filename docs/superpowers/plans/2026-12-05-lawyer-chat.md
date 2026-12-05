# «Наш юрист» — чат с юристом Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Из конструктора человек отправляет документ юристу и переписывается с ним; администраторы отвечают в разделе «Обращения».

**Architecture:** Две новые таблицы (обращение со снимком документа и сообщения), содержимое зашифровано тем же `DATA_KEY`, что документы. API пользователя в группе `requireUser`, API сотрудников под `/admin` с `requireRole(admin)`. Уведомления без данных: Telegram (тот же бот, отдельный чат) и письмо через очередь `mail_jobs`. Веб: плавающее окно в конструкторе, раздел в кабинете и раздел в админке.

**Tech Stack:** Go (chi, pgx, goose-миграции), Next.js 15 + TypeScript + Tailwind, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-05-lawyer-chat-design.md`

## Global Constraints

- Тексты интерфейса — русский; код и комментарии — английский.
- Снимок (`data`, `edits`) и тексты сообщений — только в зашифрованных колонках, AAD привязан к `rowKey{owner, requestID}` и имени колонки.
- В логи и журнал (`admin_audit`) не попадают тексты сообщений и данные документа — только id, статусы, действия.
- В Telegram и письме — только номер обращения и ссылка, без текста и данных.
- Обращение и сообщения видят только владелец и роль `admin`; чужое — `404`.
- Лимиты: 3 новых обращения в сутки, 30 сообщений в сутки на пользователя; сообщение до 2000 символов, управляющие символы (кроме `\n`) вычищаются.
- Одно незакрытое обращение на сохранённый документ: второе — `409` с id существующего.
- Сообщение пользователя переводит статус в `new`; Telegram «Новое сообщение в обращении №…» — только при переходе в `new` из `answered`/`closed`.
- Чат показывается только когда настроен юрист (`siteLawyer()` не `null`).
- Go-тесты только на базе с `test` в имени (`TEST_DATABASE_URL`).
- Изменение модели прав одобрено владельцем 05.12 вместе с дизайном; записать в `docs/decisions.md`.

## Review Focus

- Админ открывает обращение по шаблону, чья версия больше не опубликована — документ должен отрисоваться (старые версии грузятся через `docTemplate`), а не 409.
- Пользователь удаляет обращение, пока админ держит его открытым — ответ админа даёт `404` «Обращение удалено», а не 500.
- Документ, связанный с обращением, удалён — обращение и снимок остаются, `document_id` становится `NULL`, окно в конструкторе снова задаёт вопрос.
- Двойной клик «Отправить юристу» — создаётся одно обращение (второй запрос получает `409`, окно открывает существующее) для сохранённого документа.
- Сообщение из одних пробелов или управляющих символов — `400`, пустое сообщение не сохраняется.

---

### Task 1: Таблицы и хранилище

**Files:**
- Create: `apps/api/internal/db/migrations/00017_lawyer_requests.sql`
- Create: `apps/api/internal/store/lawyer.go`
- Modify: `apps/api/internal/store/crypt.go` (константы колонок)
- Test: `apps/api/internal/store/lawyer_test.go`

**Interfaces:**
- Produces:
  - `type LawyerRequest struct { ID uuid.UUID; UserID uuid.UUID; DocumentID *uuid.UUID; TemplateSlug string; TemplateVersion int; Title string; Data, Edits json.RawMessage; Complete bool; Status string; Unread int; CreatedAt, UpdatedAt time.Time }` (JSON-теги camelCase; `UserID` с тегом `json:"-"`).
  - `type LawyerMessage struct { ID int64; Author string /* "user"|"staff" */; Text string; CreatedAt time.Time }`
  - `const LawyerNew, LawyerAnswered, LawyerClosed = "new", "answered", "closed"`
  - `var ErrLawyerOpenExists = errors.New("open request exists")` — с `OpenID uuid.UUID` через `type OpenRequestError struct{ ID uuid.UUID }` (реализует `error`, `errors.Is(err, ErrLawyerOpenExists)` = true).
  - `(s *Store) CreateLawyerRequest(ctx, owner uuid.UUID, docID *uuid.UUID, slug string, version int, title string, data, edits json.RawMessage, complete bool, firstMsg string) (LawyerRequest, error)`
  - `(s *Store) ListLawyerRequests(ctx, owner uuid.UUID) ([]LawyerRequest, error)` — без `Data`/`Edits`.
  - `(s *Store) GetLawyerRequest(ctx, owner, id uuid.UUID) (LawyerRequest, []LawyerMessage, error)` — `ErrNotFound` для чужого.
  - `(s *Store) OpenLawyerRequestForDoc(ctx, owner, docID uuid.UUID) (uuid.UUID, error)` — `ErrNotFound`, если нет незакрытого.
  - `(s *Store) AddLawyerMessage(ctx, requestID uuid.UUID, author string, staffID *uuid.UUID, text string) (prevStatus string, err error)` — `user` ставит `new`, `staff` ставит `answered`; возвращает статус до изменения.
  - `(s *Store) DeleteLawyerRequest(ctx, owner, id uuid.UUID) error`
  - `(s *Store) AdminListLawyerRequests(ctx, status string) ([]LawyerRequest, error)` — `status=""` значит все; `Unread` = число сообщений пользователя после последнего сообщения сотрудника; порядок: `updated_at DESC`.
  - `(s *Store) AdminGetLawyerRequest(ctx, id uuid.UUID) (LawyerRequest, []LawyerMessage, error)`
  - `(s *Store) SetLawyerStatus(ctx, id uuid.UUID, status string) error`

- [ ] **Step 1: Миграция.** `lawyer_requests(id uuid pk, user_id uuid not null references users on delete cascade, document_id uuid null references documents on delete set null, template_slug text not null, template_version int not null, title text not null, data_enc bytea not null, edits_enc bytea not null, complete bool not null, status text not null default 'new' check (status in ('new','answered','closed')), created_at, updated_at timestamptz not null default now())`; частичный уникальный индекс `(user_id, document_id) WHERE status <> 'closed' AND document_id IS NOT NULL`; индекс `(status, updated_at desc)`. `lawyer_messages(id bigserial pk, request_id uuid not null references lawyer_requests on delete cascade, author text not null check (author in ('user','staff')), staff_id uuid null references users on delete set null, text_enc bytea not null, created_at timestamptz not null default now())`, индекс `(request_id, id)`. Down — drop обеих.

- [ ] **Step 2: Падающие тесты** в `lawyer_test.go`:
  - `TestLawyerRequestRoundTrip`: create с `firstMsg "Проверьте п. 3"` → `GetLawyerRequest` возвращает те же `Data`, `Edits`, одно сообщение `Author=="user"`, `Status=="new"`; сырой `SELECT data_enc` не содержит подстроку значения поля.
  - `TestLawyerRequestOwnerOnly`: `GetLawyerRequest` и `DeleteLawyerRequest` чужим `owner` → `ErrNotFound`.
  - `TestLawyerOneOpenPerDocument`: второй create с тем же `docID` → `errors.Is(err, ErrLawyerOpenExists)` и `OpenRequestError.ID` = id первого; после `SetLawyerStatus(closed)` create проходит.
  - `TestLawyerMessageStatus`: `AddLawyerMessage(staff)` → `prevStatus=="new"`, статус `answered`; затем `user` → `prevStatus=="answered"`, статус `new`.
  - `TestLawyerDocumentDeleteKeepsRequest`: `DeleteDocument` → обращение есть, `DocumentID == nil`.
  - `TestAdminListLawyerUnread`: user, staff, user, user → `Unread == 2`; фильтр `status="answered"` не возвращает его.

- [ ] **Step 3: Запуск** `cd apps/api && TEST_DATABASE_URL='postgres://dogovor:dogovor@localhost:5432/dogovor_test?sslmode=disable' go test -count=1 ./internal/store -run Lawyer` — FAIL (нет функций).

- [ ] **Step 4: Реализация** в `store/lawyer.go`. Колонки: `colLawyerData = "lawyer_requests.data"`, `colLawyerEdits = "lawyer_requests.edits"`, `colLawyerMsg = "lawyer_messages.text"`; ключ сообщения — `rowKey{owner, requestID}` (владелец берётся из обращения). Нарушение частичного индекса (pg код `23505`) → `OpenRequestError{ID: <id незакрытого>}`.

- [ ] **Step 5: Запуск** той же команды — PASS; весь `./internal/store` — PASS.

- [ ] **Step 6: Commit** `feat(api): lawyer requests and messages, sealed like documents`

### Task 2: API пользователя и уведомление в Telegram

**Files:**
- Create: `apps/api/internal/server/lawyer.go`
- Modify: `apps/api/internal/server/server.go` (маршруты в группе `requireUser`; поле `LawyerNotify func(string)`), `apps/api/internal/config/config.go` (`LawyerNotifyChatID` из `LAWYER_NOTIFY_CHAT_ID`), `.env.example`
- Test: `apps/api/internal/server/lawyer_test.go`

**Interfaces:**
- Consumes: всё из Task 1; `tmpl.MissingRequired(t, data) []string`; `sanitizeData`, `ValidateEdits`, `cleanTitle`, `s.docTemplate`, `s.storeErr`, `s.limiter().Hit`, `s.Store.TakeDaily`/`RefundDaily`.
- Produces (маршруты):
  - `POST /lawyer/requests/check` `{templateSlug, data}` → `200 {missing: [{id, label}]}` в порядке шагов анкеты.
  - `POST /lawyer/requests` `{templateSlug, documentId?, data, edits, title?, message?, partial}` → `201 {request}`; `422 {code:"incomplete", missing:[...]}`, если не хватает полей и `partial=false`; `409 {code:"open_exists", id}`; `429` по лимиту.
  - `GET /lawyer/requests` → `{requests}`; `GET /lawyer/requests/open?doc=<id>` → `{id}` или `404`; `GET /lawyer/requests/{id}` → `{request, messages}`; `POST /lawyer/requests/{id}/messages` `{text}` → `201 {message}`; `DELETE /lawyer/requests/{id}` → `204`.
  - `func cleanMessage(s string) (string, error)` — убирает управляющие символы кроме `\n`, обрезает пробелы; пусто или > 2000 рун → ошибка.

- [ ] **Step 1: Падающие тесты** (через `newTestServer`/`newClient`):
  - `TestLawyerCheckListsMissing`: шаблон с обязательными полями, пустые data → `missing` содержит их `label` в порядке шагов.
  - `TestLawyerCreateIncompleteNeedsPartial`: без `partial` → `422 incomplete`; с `partial:true` → `201`, `complete:false`.
  - `TestLawyerCreateGuestUnauthorized`: без сессии → `401`.
  - `TestLawyerCreateOpenExists`: два create с одним `documentId` → второй `409` с `id` первого.
  - `TestLawyerDailyLimit`: четвёртое обращение за сутки → `429`; 31-е сообщение → `429`.
  - `TestLawyerTelegramNoData`: подставить `s.LawyerNotify` со сбором текстов; create с полем «Иванов» и сообщением «Проверьте» → один текст, начинается с `"Новое обращение к юристу №"`, не содержит «Иванов» и «Проверьте»; сообщение после ответа сотрудника → `"Новое сообщение в обращении №"`; второе подряд сообщение пользователя → новых текстов нет.
  - `TestLawyerOtherUser404`: GET/POST message/DELETE чужого → `404`.
  - `TestCleanMessage`: `"  \x00привет\n "` → `"привет"`; `" \t "` → ошибка; 2001 руна → ошибка.

- [ ] **Step 2: Запуск** `go test -count=1 ./internal/server -run 'Lawyer|CleanMessage'` — FAIL.

- [ ] **Step 3: Реализация.** Номер обращения в текстах — первые 8 символов id. Ссылка: `cfg.AppURL + "/admin/lawyer/" + id`. `LawyerNotify` строится в `server.New` как `errtrack.Telegram(cfg.TelegramBotToken, cfg.LawyerNotifyChatID, "", log)` (без чата — `nil`, вызов пропускается). Лимиты: `TakeDaily(ctx, userID, "lawyer-request", 3)` и `TakeDaily(ctx, userID, "lawyer-message", 30)`; при ошибке создания — `RefundDaily`. `documentId` принимается, только если документ принадлежит пользователю (`GetDocument`), иначе `400`. Ограничение частоты на `check`: `limiter().Hit("lawyer-check:"+userID, 60, time.Hour)`.

- [ ] **Step 4: Запуск** — PASS; затем весь `go test ./...` с `TEST_DATABASE_URL` — PASS.

- [ ] **Step 5: Commit** `feat(api): users send a document to the lawyer and write in the request`

### Task 3: API администратора и письмо «Юрист ответил»

**Files:**
- Modify: `apps/api/internal/server/lawyer.go`, `apps/api/internal/server/server.go` (группа `/admin` с `requireRole(store.RoleAdmin)`), `apps/api/internal/server/mailqueue.go` (`buildMail`), `apps/api/internal/store/mail.go` (`MailLawyerReply = "lawyer_reply"`)
- Test: `apps/api/internal/server/lawyer_admin_test.go`

**Interfaces:**
- Consumes: Task 1, `s.Store.AddAudit(ctx, actor, action, target, details)`, `s.enqueueMail(ctx, kind, &userID)`, `tmpl.Render`.
- Produces:
  - `GET /admin/lawyer-requests?status=new|answered|closed` → `{requests}` (без data/edits).
  - `GET /admin/lawyer-requests/{id}` → `{request, messages, document}` где `document` — результат `tmpl.Render(t, data, edits)`; аудит `lawyer_request.view`.
  - `POST /admin/lawyer-requests/{id}/messages` `{text}` → `201`; аудит `lawyer_request.reply`; письмо `lawyer_reply` владельцу.
  - `PATCH /admin/lawyer-requests/{id}` `{status:"closed"|"new"}` → `200`; аудит `lawyer_request.status`.

- [ ] **Step 1: Падающие тесты:**
  - `TestAdminLawyerForbiddenForOthers`: роли `user`, `editor`, `lawyer` → `403`/`404` как у остальной админки.
  - `TestAdminLawyerViewAudited`: GET → в `ListAudit` запись `lawyer_request.view` с target = id; `details` не содержит ни текстов, ни данных.
  - `TestAdminLawyerOldTemplateVersion`: обращение по версии 1, опубликована версия 2 → GET `200` и `document` не пустой.
  - `TestAdminLawyerReplyMails`: ответ → статус `answered`, в очереди `mail_jobs` вид `lawyer_reply` для владельца; письмо (через `mail.Memory`) содержит ссылку `/account/lawyer/` и не содержит текста ответа.
  - `TestAdminLawyerReplyDeleted404`: владелец удалил → ответ `404`.

- [ ] **Step 2: Запуск** `go test -count=1 ./internal/server -run AdminLawyer` — FAIL.

- [ ] **Step 3: Реализация.** Тема письма «Юрист ответил на ваше обращение», текст: «Юрист ответил на ваше обращение по документу. Открыть переписку: <AppURL>/account/lawyer/<id>». Название документа в письмо не входит (может содержать данные).

- [ ] **Step 4: Запуск** — PASS; весь `go test ./...` — PASS; `make lint` — 0.

- [ ] **Step 5: Commit** `feat(api): admins answer lawyer requests; the user gets an email`

### Task 4: Веб — клиент и логика окна

**Files:**
- Create: `apps/web/src/lib/lawyer.ts`
- Test: `apps/web/src/lib/lawyer.test.ts`

**Interfaces:**
- Consumes: `api<T>()` из `src/lib/api.ts`, `ApiError`.
- Produces:
  - Типы `LawyerRequest`, `LawyerMessage`, `Missing = { id: string; label: string }`.
  - `checkRequest(slug, data): Promise<Missing[]>`, `createRequest(body): Promise<LawyerRequest>` (при `409` бросает `OpenExistsError` с `id`), `openRequestFor(docId): Promise<string | null>`, `getRequest(id)`, `sendMessage(id, text)`, `listRequests()`, `deleteRequest(id)`; админские `adminList(status?)`, `adminGet(id)`, `adminReply(id, text)`, `adminSetStatus(id, status)`.
  - `type ChatStep = "ask" | "login" | "incomplete" | "compose" | "thread"`
  - `nextStep(s: { signedIn: boolean; missing: Missing[] | null; partialOk: boolean; requestId: string | null }): ChatStep` — `requestId` → `thread`; не вошёл → `login`; `missing` непустой и не `partialOk` → `incomplete`; иначе `compose`.
  - `const LAWYER_POLL_MS = 20_000`.

- [ ] **Step 1: Падающие тесты:** `nextStep` для всех пяти исходов; `createRequest` на ответ `409 {id:"x"}` бросает `OpenExistsError` с `id === "x"` (fetch замокан, как в соседних `*.test.ts`).
- [ ] **Step 2: Запуск** `cd apps/web && npx vitest run src/lib/lawyer.test.ts` — FAIL.
- [ ] **Step 3: Реализация.**
- [ ] **Step 4: Запуск** — PASS.
- [ ] **Step 5: Commit** `feat(web): lawyer chat client and window steps`

### Task 5: Окно «Наш юрист» в конструкторе

**Files:**
- Create: `apps/web/src/components/lawyer/LawyerChat.tsx`, `apps/web/src/components/lawyer/LawyerThread.tsx` (переписка, общая с кабинетом)
- Modify: `apps/web/src/components/constructor/Constructor.tsx` (ссылка в плашке, проп `lawyerChat?: boolean`, открытие окна, переход к первому пустому полю), `ConstructorLoader` и `apps/web/src/app/(app)/c/[slug]/page.tsx` (передать `lawyerChat={siteLawyer() !== null}`)
- Test: `apps/web/e2e/lawyer-chat.spec.ts`

**Interfaces:**
- Consumes: Task 4.
- Produces: `<LawyerThread requestId={string} pollMs={number} />` — список сообщений и поле ответа; опрос идёт, только пока компонент смонтирован и вкладка видима (`document.visibilityState`).

Тексты (точные):
- ссылка в плашке после текста: «Наш юрист»;
- вопрос: «Нужна консультация юриста по документу «{название}»?», кнопки «Да» / «Нет»;
- гость: «Войдите, чтобы написать юристу» и кнопка «Войти» (черновик сохраняется как сейчас);
- модальное окно: заголовок «Документ заполнен не полностью», список пустых полей, кнопки «Заполнить до конца» / «Отправить как есть»;
- компоновка: поле «Что хотите спросить? (необязательно)», строка «Юрист увидит документ со всеми данными, которые вы ввели», кнопка «Отправить юристу»;
- после отправки: «Отправлено. Юрист ответит здесь и пришлёт письмо на почту».

- [ ] **Step 1: Падающий e2e** `lawyer-chat.spec.ts` (dev-сервер с `LAWYER_TELEGRAM` задан, как в `lawyer.spec.ts`):
  - гость: «Наш юрист» → «Да» → видит «Войдите, чтобы написать юристу»;
  - вошедший, пустая анкета: «Да» → модальное «Документ заполнен не полностью»; «Заполнить до конца» → окно закрыто, фокус в первом пустом поле;
  - снова «Да» → «Отправить как есть» → ввести вопрос → «Отправить юристу» → видит «Отправлено…» и своё сообщение;
  - перезагрузка сохранённого документа (`?doc=`) → «Наш юрист» сразу показывает переписку без вопроса.
- [ ] **Step 2: Запуск** `npx playwright test e2e/lawyer-chat.spec.ts --workers=1` — FAIL.
- [ ] **Step 3: Реализация.** Окно — фиксированное справа снизу (`fixed bottom-4 right-4`, ширина до 380px, на мобильном во всю ширину), `print:hidden`, закрывается Esc и крестиком, фокус переходит в окно при открытии. «Нет» закрывает окно. Модальное окно — существующий диалог проекта, если есть, иначе `role="dialog" aria-modal`.
- [ ] **Step 4: Запуск** — PASS; `npx tsc --noEmit` и `npx vitest run` — PASS.
- [ ] **Step 5: Commit** `feat(web): «Наш юрист» window in the constructor`

### Task 6: Кабинет — «Обращения к юристу»

**Files:**
- Create: `apps/web/src/app/(account)/account/lawyer/page.tsx`, `apps/web/src/app/(account)/account/lawyer/[id]/page.tsx`
- Modify: навигация кабинета (там же, где «Карточки» и «Чат»)
- Test: дополнить `apps/web/e2e/lawyer-chat.spec.ts`

- [ ] **Step 1: Падающий e2e:** после отправки из Task 5 → «Обращения к юристу» в кабинете → в списке название документа и статус «Ждёт ответа»; открыть → переписка; «Удалить обращение» → подтверждение «Удалить обращение и переписку? Юрист их больше не увидит» → список пуст.
- [ ] **Step 2: Запуск** — FAIL.
- [ ] **Step 3: Реализация.** Подписи статусов: `new` — «Ждёт ответа», `answered` — «Юрист ответил», `closed` — «Закрыто». Страницы `noindex` (как остальной кабинет).
- [ ] **Step 4: Запуск** — PASS.
- [ ] **Step 5: Commit** `feat(web): lawyer requests in the account`

### Task 7: Админка — «Обращения»

**Files:**
- Create: `apps/web/src/app/(admin)/admin/lawyer/page.tsx`, `apps/web/src/app/(admin)/admin/lawyer/[id]/page.tsx`
- Modify: `apps/web/src/lib/roles.ts` (раздел `"lawyer"`: в `AdminSection`, `access.admin`, `sectionPaths` = `/admin/lawyer`, `readySections`), меню `AdminShell.tsx` (подпись «Обращения»), `src/lib/roles.test.ts`
- Test: `apps/web/e2e/admin.spec.ts` (или новый блок в `lawyer-chat.spec.ts`)

- [ ] **Step 1: Падающие тесты:** vitest — `canSee("admin","lawyer")` true, `canSee("lawyer","lawyer")` false. e2e: админ → «Обращения» → фильтр «Новые» показывает обращение из Task 5 → карточка: слева документ (`DocSheet`), справа переписка → «Ответить» → статус «Юрист ответил»; пользователь в окне конструктора видит ответ после перезагрузки; письмо «Юрист ответил на ваше обращение» в Mailpit (`mailToken`-подобный поиск по теме). «Закрыть» → статус «Закрыто».
- [ ] **Step 2: Запуск** — FAIL.
- [ ] **Step 3: Реализация.** Документ — `<DocSheet doc={document} />` из ответа `adminGet`. Отметка «Отправлено с незаполненными полями», если `complete=false`.
- [ ] **Step 4: Запуск** — PASS; `npx vitest run`, `npx tsc --noEmit`, `make lint` — PASS.
- [ ] **Step 5: Commit** `feat(web): admins answer lawyer requests`

### Task 8: Документы проекта и полная проверка

**Files:**
- Modify: `docs/data-privacy.md`, `docs/decisions.md`, `STATUS.md`, `docs/02-product-spec.md` («Открытые вопросы»: согласие на передачу документа сотруднику — вопрос юристу), `.env.example` (если не сделано в Task 2)

- [ ] **Step 1:** `data-privacy.md` — таблицы `lawyer_requests`/`lawyer_messages`: что хранится (снимок документа и сообщения, зашифрованы), кто видит (владелец и администраторы), как удаляется (пользователем — кнопкой; с аккаунтом — каскадом; при удалении документа снимок остаётся), что уходит в Telegram и письмо (только номер и ссылка).
- [ ] **Step 2:** `decisions.md` — строка «05.12: администраторы видят документы, которые человек сам отправил юристу; каждый просмотр — в журнале; одобрено владельцем вместе с дизайном».
- [ ] **Step 3: Полная проверка:** `make lint`; `cd apps/web && npx vitest run && npx tsc --noEmit`; Go `TEST_DATABASE_URL=… go test -count=1 ./...`; e2e — два полных прогона подряд зелёные (перед каждым сброс `usage_counters` и `rate_buckets`).
- [ ] **Step 4: Commit** `docs: lawyer chat in data privacy, decisions and status`
