# Лимиты за интерфейсом и одно уведомление на все серверы — план

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** все лимиты частоты API идут через интерфейс `Limiter` (по умолчанию Postgres), а уведомление об ошибке в Telegram приходит один раз на все экземпляры API.

**Architecture:** `server.Limiter` с одним методом `Hit`; `Server.Limits`, доступ через `s.limiter()` (если не задан — `Store`, как `s.storage()` у картинок). `errtrack` получает необязательную функцию `Claim`; сервер передаёт обёртку над `limiter().Hit` с таймаутом и ключами в пространстве имён экземпляра.

**Tech Stack:** Go, pgx, Postgres (`rate_buckets`).

**Spec:** `docs/superpowers/specs/2026-12-04-limiter-interface-design.md`

## Global Constraints
- Поведение лимитов не меняется: те же ключи, пределы, окна, тексты 429; ошибка базы — запрос пропускается (как сейчас).
- Дневные квоты (`TakeDaily`, `TakeDailyN`, `UsedDaily`, `ReleaseDaily`) и кэш шаблонов не трогаем.
- Уведомление: общая проверка — после проверки в памяти; ошибка общей проверки или таймаут 2 с — уведомление уходит.
- Ключи в общей проверке: `"errtrack:" + <пространство имён> + ":" + key`, где key — `"notice:"+kind` или `"notices"`; пространство имён — `s.mailQueue` (в работе `main`, у тестовых серверов своё случайное).
- Никаких персональных данных в ключах и журналах. Тесты Go — только на `TEST_DATABASE_URL` с `test`.

## Review Focus
1. Пропущенное прямое обращение `Store.Hit` в обработчике (в том числе `mfa.go`, `ai.go`) — интерфейс тогда ничего не заменяет. Тест на исходники в Task 1.
2. `Claim` вызывается под `t.mu` — запрос в базу под мьютексом заблокирует все ошибки процесса. Тест в Task 2: `Claim`, который ждёт, не держит другие вызовы `noticeOnce`.
3. Общий предел «5 в час» в тестах на общей тестовой базе копится между прогонами и ломает тесты через час — у каждого тестового сервера своё пространство имён (Task 3).
4. Тестовые серверы, собранные литералом `&Server{…}` без `Limits`, падают с nil — `s.limiter()` возвращает `Store` (Task 1).
5. Отказ общей проверки помечает вид отправленным на этом сервере на час, чтобы не спрашивать базу на каждую повторную ошибку (Task 2).

---

### Task 1: интерфейс `Limiter`, все лимиты через него

**Files:**
- Create: `apps/api/internal/server/limiter.go`
- Modify: `auth.go` (`limit`), `mfa.go:137`, `ai.go:101`, `ai.go:498`, `checks.go:42`, `calc.go:139`, `server.go` (поле)
- Test: `apps/api/internal/server/limiter_test.go`

**Interfaces:**
- Produces: `type Limiter interface { Hit(ctx context.Context, key string, limit int, window time.Duration) (bool, error) }`; поле `Server.Limits Limiter`; `func (s *Server) limiter() Limiter` (nil → `s.Store`).

- [ ] **Step 1: тесты.** `denyAll` — `Limiter`, всегда `(false, nil)`, считает вызовы.
  - `TestDeniedLimiterAnswers429`: таблица запросов — `POST /auth/login`, `POST /auth/register`, `POST /calc/…` (любой расчёт), `POST /checks` (с вошедшим пользователем), запрос к ИИ (с вошедшим пользователем) — на сервере с `Limits = denyAll` каждый отвечает 429, и `denyAll` вызван.
  - `TestNoDirectStoreHit`: читает все не-тестовые `.go` в `internal/server`; ни в одном нет `Store.Hit(`.
  - `TestLimiterDefaultsToStore`: `(&Server{Store: st}).limiter()` — это `st`.
- [ ] **Step 2:** `go test ./internal/server -run 'DeniedLimiter|NoDirectStoreHit|LimiterDefaults' -count=1` — FAIL (не компилируется, затем 429 не приходит на всех путях / находит `Store.Hit(`).
- [ ] **Step 3:** `limiter.go` с интерфейсом и `limiter()`; заменить все `s.Store.Hit(` на `s.limiter().Hit(`. `New` не меняется (по умолчанию `Store`).
- [ ] **Step 4:** те же тесты и `make test-api` — PASS.
- [ ] **Step 5:** коммит `refactor(api): rate limits behind a Limiter interface (Postgres by default)`.

### Task 2: `errtrack` — общая проверка уведомлений

**Files:**
- Modify: `apps/api/internal/errtrack/errtrack.go` (`Options`, `Tracker`, `noticeOnce`)
- Test: `apps/api/internal/errtrack/errtrack_test.go`

**Interfaces:**
- Produces: `Options.Claim func(key string, limit int, window time.Duration) bool` (nil — как сейчас). Ключи, которые трекер передаёт: `"notice:"+kind` с limit 1 и `"notices"` с limit `maxNoticesPerHour`, окно `noticeEvery`.

- [ ] **Step 1: тесты.** `sharedClaim` — счётчик в памяти по ключу (как `rate_buckets` в одном окне), общий для двух трекеров.
  - `TestNoticeOnceAcrossTrackers`: два трекера с общим `sharedClaim`, одна и та же ошибка в каждом — одно уведомление всего.
  - `TestNoticeCapAcrossTrackers`: шесть разных видов ошибок поочерёдно на двух трекерах — пять уведомлений всего.
  - `TestClaimDeniedSilences`: `Claim` всегда `false` — уведомлений нет; второй вызов того же вида `Claim` не вызывает (вид помечен на этом трекере).
  - `TestNoClaimUnchanged`: без `Claim` — уведомление, как сейчас (существующие тесты тоже).
  - `TestSlowClaimDoesNotHoldOthers`: `Claim` для вида A ждёт канал; `noticeOnce` для вида B в это время завершается.
- [ ] **Step 2:** `go test ./internal/errtrack -count=1 -race` — FAIL.
- [ ] **Step 3:** в `noticeOnce` после проверки в памяти (под `t.mu`) отпустить мьютекс, вызвать `Claim("notice:"+kind, 1, noticeEvery)`, затем `Claim("notices", maxNoticesPerHour, noticeEvery)`; при отказе вида — записать `t.seen[kind]` и выйти; при отказе общего предела — `t.skipped++` и `t.seen[kind]`. Счётчики в памяти (`notices`, `seen`) обновлять под мьютексом, как сейчас.
- [ ] **Step 4:** `go test ./internal/errtrack -count=1 -race` — PASS.
- [ ] **Step 5:** коммит `feat(errtrack): one error notice for all API instances via a shared claim`.

### Task 3: сервер передаёт общую проверку через `Limiter`

**Files:**
- Modify: `apps/api/internal/server/limiter.go` (`claimNotice`), `server.go` (`errtrack.Options.Claim: s.claimNotice` — трекер создаётся до `s`, поэтому замыкание или установка после создания `s`)
- Docs: `docs/decisions.md` (строка), `docs/04-architecture.md` (лимиты и уведомления), `docs/runbook.md` (раздел GlitchTip: одно уведомление на все серверы), спецификация — статус «реализовано»
- Test: `apps/api/internal/server/limiter_test.go`

**Interfaces:**
- Consumes: `Limiter`, `s.limiter()` (Task 1); `Options.Claim` (Task 2).
- Produces: `func (s *Server) claimNotice(key string, limit int, window time.Duration) bool`.

- [ ] **Step 1: тесты.**
  - `TestClaimNoticeSharedBetweenInstances`: два сервера на одной тестовой базе с одним `mailQueue` — `claimNotice("notice:x", 1, time.Hour)`: первый `true`, второй `false`; сервер с другим `mailQueue` — `true`.
  - `TestClaimNoticeFailsOpen`: `Limits` возвращает ошибку — `true`; `Limits`, который ждёт дольше таймаута, — `true` не позже чем через 3 с (таймаут подменяемой переменной `claimTimeout = 2*time.Second`, в тесте 100 мс).
- [ ] **Step 2:** `go test ./internal/server -run ClaimNotice -count=1` — FAIL.
- [ ] **Step 3:** `claimNotice` — `context.WithTimeout(context.Background(), claimTimeout)`, ключ `"errtrack:"+s.mailQueue+":"+key`, ошибка — `true` (в журнал «notice claim» без ключа). Подключить в `New`.
- [ ] **Step 4:** `make test-api`, `make lint` — PASS; e2e дважды после сброса счётчиков — 50/50.
- [ ] **Step 5:** документы; коммит `feat(api): error notices claimed through the shared limiter; docs`.
