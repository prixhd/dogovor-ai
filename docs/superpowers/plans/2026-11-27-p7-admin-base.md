# P7. Основа админки: план реализации

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** роли пользователей, закрытый раздел `/admin` с пользователями, статистикой и журналом действий, команда для назначения первого администратора.

**Architecture:** роль и блокировка хранятся в `users`; сессия несёт роль, middleware `requireRole` отдаёт 404 всем, у кого нет нужной роли (админка не должна обнаруживаться). Каждое изменение в админке пишется в таблицу `admin_audit`. Статистика считается запросами по `users`, `documents` и существующему счётчику `usage_counters` (subject `global`, kind `ai`). Фронт: новая группа маршрутов `(admin)` с собственной оболочкой в стиле кабинета.

**Tech Stack:** Go (chi, pgx, goose), Next.js 15 App Router, Tailwind 4, Vitest, Playwright.

**Spec:** `private/10-plan-production.md`, этап P7 (файл не в git; лежит локально у владельца). Решение и объём: `private/09-mvp-itogi-i-resheniya.md`.

## Global Constraints

- Роли ровно четыре: `user`, `editor` (статьи), `lawyer` (шаблоны и их проверка), `admin` (всё).
- Первый администратор создаётся командой `make admin EMAIL=...`.
- Обычный пользователь получает **404** на любом адресе админки (и в API, и на сайте).
- Все действия в админке пишутся в журнал (кто, что, когда).
- Интерфейс по-русски, код и комментарии по-английски (`CLAUDE.md`).
- Запросы в БД всегда параметризованы; персональные данные в логи не пишем.
- Миграции только добавляют (обратно совместимы), существующие тесты не ломаются.
- После каждой задачи: `make test` и `make lint` зелёные, коммит `P7: <суть>`.
- Спецификация упоминает в статистике «расходы ИИ по дням». Учёт стоимости появится в P1 (платный ИИ); в P7 показываем число ИИ-запросов по дням, карточку расходов добавит P1.

## Review Focus

1. **Администратор понижает или блокирует сам себя** — и все остаются без админки. Ожидание: API отклоняет изменение своей роли и свою блокировку (400, понятное сообщение). Тест в задаче 3.
2. **Заблокированный пользователь с уже открытой сессией** продолжает работать. Ожидание: при блокировке его сессии удаляются, повторный вход отклоняется сообщением «Аккаунт заблокирован». Тест в задачах 1 и 3.
3. **Поиск пользователей со спецсимволами** (`%`, `_`, `'`) ломает запрос или находит всех. Ожидание: ищется буквально. Тест в задаче 1.
4. **Редактор или юрист** открывает управление пользователями. Ожидание: 404 на `/admin/users`, `/admin/stats`, `/admin/audit` в API; на сайте в меню админки нет этих пунктов. Тест в задачах 3 и 5.
5. **Неизвестная роль или несуществующий пользователь** в запросе на изменение. Ожидание: 400 «Неизвестная роль» и 404 «Пользователь не найден», журнал не пишется. Тест в задаче 3.

---

## File Structure

| Файл | Ответственность |
|---|---|
| `apps/api/internal/db/migrations/00003_admin.sql` | `users.role`, `users.blocked_at`, таблица `admin_audit` |
| `apps/api/internal/store/store.go` (изменить) | `User.Role`, `User.BlockedAt`, сессия игнорирует заблокированных |
| `apps/api/internal/store/admin.go` | запросы админки: список пользователей, роль, блокировка, статистика, журнал |
| `apps/api/internal/store/admin_test.go` | тесты запросов админки |
| `apps/api/internal/server/admin.go` | `requireRole`, обработчики `/admin/*` |
| `apps/api/internal/server/admin_test.go` | тесты доступа и действий |
| `apps/api/cmd/admin/main.go` | CLI: назначить роль по почте |
| `apps/api/Dockerfile`, `Makefile` (изменить) | сборка CLI в образ, цель `make admin` |
| `apps/web/src/lib/roles.ts` (+ `roles.test.ts`) | роли, подписи, какие разделы доступны роли |
| `apps/web/src/components/admin/AdminShell.tsx` | оболочка админки, защита по роли |
| `apps/web/src/app/(admin)/admin/{page,users/page,audit/page}.tsx`, `layout.tsx` | страницы админки |
| `apps/web/e2e/admin.spec.ts` | e2e админки |

---

### Task 1: Роли, блокировка и журнал в базе

**Files:**
- Create: `apps/api/internal/db/migrations/00003_admin.sql`
- Create: `apps/api/internal/store/admin.go`, `apps/api/internal/store/admin_test.go`
- Modify: `apps/api/internal/store/store.go` (`User`, `userCols`, `scanUser`, `SessionByToken`)

**Interfaces:**
- Produces:
  - `type Role string`; константы `RoleUser="user"`, `RoleEditor="editor"`, `RoleLawyer="lawyer"`, `RoleAdmin="admin"`; `func ValidRole(r string) bool`
  - `User` получает поля `Role Role \`json:"role"\`` и `BlockedAt *time.Time \`json:"blockedAt,omitempty"\``
  - `var ErrBlocked = errors.New("blocked")`
  - `func (s *Store) ListUsers(ctx, q string, limit, offset int) ([]UserRow, int, error)`, где `UserRow{User; Documents int}`, второй результат — общее число найденных
  - `func (s *Store) UserByID(ctx, id uuid.UUID) (User, error)`
  - `func (s *Store) SetRole(ctx, id uuid.UUID, role Role) (User, error)`
  - `func (s *Store) SetBlocked(ctx, id uuid.UUID, blocked bool) (User, error)` — при `true` удаляет все сессии пользователя
  - `func (s *Store) Stats(ctx, days int) (Stats, error)`, где `Stats{Totals StatTotals; Days []StatDay}`, `StatTotals{Users, Documents, Parties, AIToday int}`, `StatDay{Day string /*YYYY-MM-DD*/; Registrations, Documents, AIRequests int}`; дни без событий присутствуют с нулями, по возрастанию даты
  - `func (s *Store) AddAudit(ctx, actor uuid.UUID, action, target string, details map[string]any) error`
  - `func (s *Store) ListAudit(ctx, limit, offset int) ([]AuditEntry, error)`, где `AuditEntry{ID uuid.UUID; ActorEmail, Action, Target string; Details map[string]any; CreatedAt time.Time}`, новые сверху

- [ ] **Step 1: Миграция `00003_admin.sql`**: `ALTER TABLE users ADD COLUMN role text NOT NULL DEFAULT 'user' CHECK (role IN ('user','editor','lawyer','admin'))`, `ADD COLUMN blocked_at timestamptz`; таблица `admin_audit (id uuid PK, actor_id uuid REFERENCES users(id) ON DELETE SET NULL, action text NOT NULL, target text NOT NULL DEFAULT '', details jsonb NOT NULL DEFAULT '{}', created_at timestamptz NOT NULL DEFAULT now())` и индекс по `created_at DESC`. Down удаляет всё добавленное.

- [ ] **Step 2: Падающие тесты в `admin_test.go`**
  - `TestRoleDefaultsToUser`: `CreateUser` → `u.Role == RoleUser`, `u.BlockedAt == nil`.
  - `TestSetRoleAndBlock`: `SetRole(admin)` → роль `admin`; создать сессию, `SetBlocked(true)` → `SessionByToken` возвращает `ErrNotFound`, `BlockedAt != nil`; `SetBlocked(false)` → `BlockedAt == nil`.
  - `TestListUsersSearchIsLiteral`: два пользователя `a%b@test.ru` и `axb@test.ru`; `ListUsers(ctx, "a%b", 50, 0)` возвращает ровно одного; `ListUsers(ctx, "'", 50, 0)` без ошибки.
  - `TestListUsersCountsDocuments`: у пользователя 2 документа → `Documents == 2`, `total >= 1`.
  - `TestStatsHasEveryDay`: `Stats(ctx, 7)` → `len(Days) == 7`, последний `Day` равен сегодняшней UTC-дате, `Totals.Users >= 1`.
  - `TestAuditRoundTrip`: `AddAudit(actor, "user.role", targetID, {"role":"editor"})` → `ListAudit` первой записью отдаёт её с `ActorEmail` актёра.
  - `TestSetRoleUnknownUser`: `SetRole(uuid.New(), RoleAdmin)` → `ErrNotFound`.

- [ ] **Step 3: Запуск** `cd apps/api && TEST_DATABASE_URL=$DATABASE_URL go test ./internal/store/ -run 'Role|Block|ListUsers|Stats|Audit' -count=1` → FAIL (нет функций).

- [ ] **Step 4: Реализация.** Обновить `userCols`/`scanUser`/`SessionByToken` (добавить `role`, `blocked_at`; в `SessionByToken` условие `u.blocked_at IS NULL`). Поиск: `email ILIKE $1 ESCAPE '\' OR name ILIKE $1 ESCAPE '\'` с экранированием `\`, `%`, `_` в Go перед подстановкой `%q%`. Статистика: `generate_series` по дням (UTC) с `LEFT JOIN` агрегатов по `users.created_at`, `documents.created_at` и `usage_counters` (`subject='global' AND kind='ai'`). `limit` ограничить сверху 100.

- [ ] **Step 5: Запуск** той же команды → PASS; затем `make test` → все пакеты ok.

- [ ] **Step 6: Коммит** `P7: roles, blocking and admin audit in the database`.

---

### Task 2: Вход учитывает блокировку, `/auth/me` отдаёт роль

**Files:**
- Modify: `apps/api/internal/server/auth.go` (`publicUser`, `toPublic`, `login`, `yandexCallback`)
- Test: `apps/api/internal/server/auth_test.go`

**Interfaces:**
- Consumes: `User.Role`, `User.BlockedAt` (задача 1).
- Produces: `publicUser` получает `Role string \`json:"role"\``. Ответ `/auth/me`: `{"user":{"id","email","name","role"}}`.

- [ ] **Step 1: Падающие тесты**
  - `TestMeReturnsRole`: после регистрации `/auth/me` содержит `"role":"user"`.
  - `TestBlockedUserCannotLogin`: зарегистрировать, `SetBlocked(true)` через `s.Store`, вход с верным паролем → 403, тело содержит `"error":"blocked"` и сообщение «Аккаунт заблокирован. Напишите в поддержку».
- [ ] **Step 2: Запуск** `go test ./internal/server/ -run 'MeReturnsRole|BlockedUser' -count=1` → FAIL.
- [ ] **Step 3: Реализация.** В `login` после проверки пароля: если `u.BlockedAt != nil` → 403 с этим кодом и текстом. В `yandexCallback` заблокированного отправлять на `/login?error=blocked`; в `AuthForm` (web) добавить текст для `error=blocked` (тот же).
- [ ] **Step 4: Запуск** → PASS, `make test` → ok.
- [ ] **Step 5: Коммит** `P7: blocked users cannot sign in, /auth/me returns role`.

---

### Task 3: API админки

**Files:**
- Create: `apps/api/internal/server/admin.go`, `apps/api/internal/server/admin_test.go`
- Modify: `apps/api/internal/server/server.go` (маршруты)

**Interfaces:**
- Consumes: всё из задачи 1, `sessionFrom`, `s.storeErr`, `httpx.Decode`.
- Produces:
  - `func requireRole(roles ...store.Role) func(http.Handler) http.Handler` — без сессии или с другой ролью отвечает `404 {"error":"not_found"}`.
  - Маршруты (внутри группы с `withSession, csrfProtect`, только `admin`):
    - `GET /admin/users?q=&page=` → `{"users":[UserRow...],"total":N,"page":P,"pageSize":50}`
    - `PATCH /admin/users/{id}` тело `{"role"?: string, "blocked"?: bool}` → `{"user": User}`
    - `GET /admin/stats?days=30` (1..365, по умолчанию 30) → `Stats`
    - `GET /admin/audit?page=` → `{"entries":[AuditEntry...]}`
  - Действия журнала: `user.role` (details `{"from","to"}`), `user.block`, `user.unblock`; `target` — id пользователя.

- [ ] **Step 1: Падающие тесты в `admin_test.go`** (используют `newTestServer`, `newClient`; администратора делать через `s.Store.SetRole`)
  - `TestAdminRoutesHiddenFromNonAdmins`: для анонима, обычного пользователя, `editor` и `lawyer` каждый из 4 маршрутов → 404.
  - `TestAdminListsAndSearchesUsers`: админ видит себя в `/admin/users`, `?q=<часть почты другого>` возвращает одного.
  - `TestAdminChangesRoleAndAudits`: `PATCH {"role":"lawyer"}` → 200, роль изменилась; `/admin/audit` первой записью `user.role` с `{"from":"user","to":"lawyer"}`.
  - `TestAdminBlocksUserAndKillsSession`: пользователь залогинен; админ `PATCH {"blocked":true}` → у пользователя `/auth/me` отдаёт `"user":null`.
  - `TestAdminCannotChangeOwnRoleOrBlockSelf`: `PATCH` своего id с `role:"user"` → 400 «Нельзя изменить собственную роль»; с `blocked:true` → 400 «Нельзя заблокировать себя».
  - `TestAdminValidation`: `role:"boss"` → 400 «Неизвестная роль»; несуществующий id → 404 «Пользователь не найден»; в обоих случаях журнал не пополнился.
  - `TestAdminStatsDays`: `?days=7` → 7 дней; `?days=0` и `?days=1000` → 400.
- [ ] **Step 2: Запуск** `go test ./internal/server/ -run Admin -count=1` → FAIL.
- [ ] **Step 3: Реализация** обработчиков `adminListUsers`, `adminUpdateUser`, `adminStats`, `adminAudit` и `requireRole`. Роль и блокировка в одном `PATCH` применяются обе; журнал пишется после успешного изменения.
- [ ] **Step 4: Запуск** → PASS; `make test`, `make lint` → ok.
- [ ] **Step 5: Коммит** `P7: admin API (users, roles, blocking, stats, audit)`.

---

### Task 4: Команда `make admin`

**Files:**
- Create: `apps/api/cmd/admin/main.go`
- Create: `apps/api/internal/store/admin_cli_test.go` (или в `admin_test.go`)
- Modify: `apps/api/internal/store/admin.go`, `apps/api/Dockerfile`, `Makefile`, `README.md` (раздел «Команды»)

**Interfaces:**
- Produces: `func (s *Store) SetRoleByEmail(ctx, email string, role Role) (User, error)` (нормализует почту; нет пользователя → `ErrNotFound`). CLI: `admin -email <почта> [-role admin]`, читает `DATABASE_URL`, применяет миграции через `db.Open`, печатает `<почта>: роль <роль>`; ошибки: «Пользователь не найден: сначала зарегистрируйтесь на сайте», «Неизвестная роль», выход с кодом 1. Действие пишется в журнал с `actor_id = NULL`, action `user.role.cli`.

- [ ] **Step 1: Падающий тест** `TestSetRoleByEmail`: `SetRoleByEmail(ctx, "  UPPER@Test.ru ", RoleAdmin)` для пользователя `upper@test.ru` → роль `admin`; неизвестная почта → `ErrNotFound`.
- [ ] **Step 2: Запуск** → FAIL. **Step 3:** реализация + `cmd/admin/main.go`. Dockerfile собирает второй бинарь `/app/admin`. `Makefile`: цель `admin` — если контейнер `api` запущен, `$(COMPOSE) --profile full exec api /app/admin -email $(EMAIL) -role $(or $(ROLE),admin)`, иначе `cd apps/api && go run ./cmd/admin -email $(EMAIL) -role $(or $(ROLE),admin)`; без `EMAIL` печатает подсказку `make admin EMAIL=you@example.ru`.
- [ ] **Step 4: Проверка:** тест PASS; вручную `make admin EMAIL=<зарегистрированная почта>` печатает «роль admin»; `make admin` без почты печатает подсказку.
- [ ] **Step 5: Коммит** `P7: make admin command to grant roles`.

---

### Task 5: Админка на сайте

**Files:**
- Create: `apps/web/src/lib/roles.ts`, `apps/web/src/lib/roles.test.ts`
- Create: `apps/web/src/components/admin/AdminShell.tsx`
- Create: `apps/web/src/app/(admin)/layout.tsx`, `(admin)/admin/page.tsx`, `(admin)/admin/users/page.tsx`, `(admin)/admin/audit/page.tsx`
- Modify: `apps/web/src/lib/auth.tsx` (`User.role`), `apps/web/src/components/account/AccountShell.tsx` (пункт «Админка» для персонала), `apps/web/src/app/robots.ts` (запретить `/admin`)

**Interfaces:**
- Consumes: API из задачи 3, `role` из `/auth/me` (задача 2).
- Produces (`roles.ts`):
  - `type Role = "user" | "editor" | "lawyer" | "admin"`; `roleLabels: Record<Role,string>` = `{user:"Пользователь", editor:"Редактор статей", lawyer:"Юрист", admin:"Администратор"}`
  - `isStaff(role?: Role): boolean` — true для `editor|lawyer|admin`
  - `type AdminSection = "overview" | "users" | "audit" | "templates" | "articles"`; `canSee(role: Role, s: AdminSection): boolean` — `admin` видит всё; `lawyer` — только `templates`; `editor` — только `articles`; `user` — ничего. (Разделы `templates`, `articles` появятся в P9/P10; в P7 меню показывает их только если они уже есть в списке маршрутов.)

- [ ] **Step 1: Падающий тест `roles.test.ts`:** таблица `canSee` для всех 4 ролей × 5 разделов по правилу выше; `isStaff("user") === false`, `isStaff(undefined) === false`.
- [ ] **Step 2: Запуск** `cd apps/web && npm test` → FAIL. **Step 3:** реализация `roles.ts`.
- [ ] **Step 4: Оболочка и страницы.** `AdminShell` повторяет визуальный язык `AccountShell` (боковая панель, панель контента); пока `useAuth()` грузится — скелетон; если `!isStaff(user?.role)` — рендерит ту же страницу 404, что `app/not-found.tsx` (вынести её содержимое в компонент `NotFoundView` и использовать в обоих местах). Меню по `canSee`. Страницы:
  - **Обзор** (`/admin`): 4 карточки итогов (`Пользователи`, `Документы`, `Карточки`, `ИИ сегодня`) и столбчатый график за 30 дней на CSS (регистрации, документы, ИИ — переключатель), переключатель периода 7/30/90.
  - **Пользователи** (`/admin/users`): поиск (с задержкой 300 мс), таблица (почта, имя, роль, документов, дата регистрации, статус), выбор роли в строке, кнопка «Заблокировать/Разблокировать» с модалкой подтверждения, пагинация по 50. Ошибки API показываются тостом с текстом из ответа. Свою строку пометить «это вы», роль и блокировку для себя отключить.
  - **Журнал** (`/admin/audit`): таблица (когда, кто, действие по-русски: `user.role` → «Смена роли», `user.block` → «Блокировка», `user.unblock` → «Разблокировка», `user.role.cli` → «Роль через консоль», что изменилось).
  - Метаданные `robots: { index: false }`.
- [ ] **Step 5: Проверка:** `npm test`, `make lint` → зелёные; в браузере на 1440 и 360 px страницы без горизонтальной прокрутки; обычный пользователь на `/admin` видит 404.
- [ ] **Step 6: Коммит** `P7: admin UI (overview, users, audit)`.

---

### Task 6: e2e админки и документация

**Files:**
- Create: `apps/web/e2e/admin.spec.ts`
- Modify: `STATUS.md` (журнал этапа), `README.md` (как стать администратором)

**Interfaces:**
- Consumes: всё выше; CLI из задачи 4 (e2e вызывает `go run ./cmd/admin` из `apps/api` через `child_process.execFileSync` с `DATABASE_URL` из окружения).

- [ ] **Step 1: e2e `admin.spec.ts`:**
  - обычный пользователь открывает `/admin` → видит «404»; в кабинете нет пункта «Админка»;
  - второй пользователь получает `admin` через CLI, перелогинивается → в кабинете пункт «Админка», на `/admin` видны 4 карточки итогов;
  - админ находит первого пользователя поиском, ставит роль «Юрист» → тост об успехе, в «Журнале» первая строка «Смена роли»;
  - админ блокирует первого → у первого (отдельный контекст браузера) после перезагрузки кабинета редирект на `/login`, вход показывает «Аккаунт заблокирован».
- [ ] **Step 2: Запуск** `make e2e` (при запущенном `make dev`) → все сценарии зелёные, включая старые.
- [ ] **Step 3: Документация:** в `README.md` раздел «Админка»: `make admin EMAIL=...`, роли и что каждая видит; запись этапа в `STATUS.md`.
- [ ] **Step 4: Коммит** `P7: admin e2e and docs`. Отметить P7 `[x]` в `private/10-plan-production.md` (файл не коммитится).

---

## Дальше

P8 (шаблоны в базе с версиями), P9 (редактор шаблонов) и P10 (статьи) получат отдельные планы после P7: они зависят от ролей и журнала, которые появятся здесь.
