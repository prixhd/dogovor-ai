# P8. Шаблоны в базе: план реализации

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** шаблоны хранятся в Postgres с версиями и статусами проверки; сайт показывает только опубликованные; сохранённый документ всегда открывается и скачивается в той версии шаблона, по которой создан.

**Architecture:** таблицы `templates` (какая версия опубликована) и `template_versions` (неизменяемый исходник YAML каждой версии + статус проверки). При старте API шесть YAML-файлов из `templates/` засеиваются в базу, если их там ещё нет; дальше источник истины — база. В API `TemplateService` держит реестр опубликованных шаблонов (атомарно подменяется при публикации) и кеш разобранных версий (версии неизменяемы, кеш вечный). Формат шаблона, валидатор и рендер не меняются.

**Tech Stack:** Go (pgx, goose), Next.js 15, Vitest, Playwright.

**Spec:** `private/10-plan-production.md`, этап P8 (локальный файл). Зависит от P7 (ветка `p7-admin`): роли и журнал.

## Global Constraints

- Каждое сохранение создаёт новую версию; опубликованная версия отмечена отдельно.
- Сохранённые документы ссылаются на свою версию и открываются в ней, даже если шаблон поменялся.
- Статусы версии: `draft` (черновик) → `review` (на проверке) → `reviewed` (проверен юристом, хранится кто и когда). «Снят с публикации» = у шаблона нет опубликованной версии.
- На сайте только опубликованные шаблоны; непроверенные показываются с пометкой «черновик», как сейчас (поле `status` в API: `reviewed` или `draft`).
- Текущие 6 YAML-файлов — начальные данные. Формат шаблона не меняется.
- Кеш опубликованных шаблонов в API со сбросом при публикации.
- Готово, когда: золотые тесты проходят на шаблонах из базы; старый документ открывается в своей версии после правки шаблона.
- В YAML есть поля `version`, `status`, `reviewed_at`; для шаблонов из базы их значения **перекрываются** данными из БД (версия, статус, дата проверки).
- HTTP-методы для создания версий и публикации появятся в P9 (редактор); в P8 — только слой данных и сервис.
- После каждой задачи `make test` и `make lint` зелёные, коммит `P8: <суть>`.

## Review Focus

1. **Черновик утекает на сайт:** `GET /templates/{slug}?version=N` для версии, которая никогда не публиковалась, отдаёт её. Ожидание: 404. Тест в задаче 3.
2. **Документ ссылается на версию, которой нет** (удалили вручную, повреждённые данные). Ожидание: открытие и экспорт отвечают 409 «Шаблон документа больше не доступен», без паники. Тест в задаче 3.
3. **Повторный старт API** засеивает шаблоны повторно и плодит версии или перетирает правки из админки. Ожидание: сеется только отсутствующий `slug`, существующие не трогаются. Тест в задаче 2.
4. **Снятый с публикации шаблон** остаётся в каталоге или ломает уже сохранённые по нему документы. Ожидание: из каталога пропадает, документы по нему открываются и скачиваются. Тест в задаче 3.
5. **Битый YAML в базе** (сохранённая версия не проходит валидатор) роняет старт API или перезагрузку реестра. Ожидание: такая версия пропускается с ошибкой в логе, остальные шаблоны работают. Тест в задаче 2.

---

## File Structure

| Файл | Ответственность |
|---|---|
| `apps/api/internal/db/migrations/00004_templates.sql` | таблицы `templates`, `template_versions` |
| `apps/api/internal/store/templates.go` (+ `_test.go`) | запросы: сев, версии, статусы, публикация |
| `apps/api/internal/tmpl/load.go` (изменить) | `NewRegistry` |
| `apps/api/internal/server/tplservice.go` (+ `_test.go`) | `TemplateService`: сев, реестр опубликованных, кеш версий |
| `apps/api/internal/server/*.go` (изменить) | все обращения к шаблонам через сервис; версия документа |
| `apps/web/src/components/constructor/*` (изменить) | конструктор берёт версию шаблона из документа |

---

### Task 1: Таблицы и запросы

**Files:**
- Create: `apps/api/internal/db/migrations/00004_templates.sql`, `apps/api/internal/store/templates.go`, `apps/api/internal/store/templates_test.go`

**Interfaces:**
- Produces:
  - `type TemplateVersion struct { Slug string; Version int; Source string; Status string; ReviewedBy *uuid.UUID; ReviewedAt *time.Time; CreatedBy *uuid.UUID; CreatedAt time.Time; PublishedAt *time.Time }` (json-теги camelCase)
  - статусы: `TplDraft = "draft"`, `TplReview = "review"`, `TplReviewed = "reviewed"`; `func ValidTplStatus(s string) bool`
  - `func (s *Store) SeedTemplate(ctx, slug, source string, reviewed bool) (bool, error)` — если `slug` нет: создаёт шаблон, версию 1 (`reviewed` → статус `reviewed`, иначе `draft`), публикует её; возвращает `true`. Если есть — ничего не делает, `false`.
  - `func (s *Store) PublishedTemplateVersions(ctx) ([]TemplateVersion, error)` — опубликованная версия каждого шаблона
  - `func (s *Store) GetTemplateVersion(ctx, slug string, version int) (TemplateVersion, error)` — `ErrNotFound`, если нет
  - `func (s *Store) SaveTemplateVersion(ctx, slug, source string, actor uuid.UUID) (TemplateVersion, error)` — новая версия `max+1` со статусом `draft`; новый `slug` создаёт неопубликованный шаблон; `actor` может быть `uuid.Nil`
  - `func (s *Store) SetTemplateVersionStatus(ctx, slug string, version int, status string, actor uuid.UUID) (TemplateVersion, error)` — `reviewed` проставляет `reviewed_by/at`, другие статусы их очищают
  - `func (s *Store) PublishTemplateVersion(ctx, slug string, version int) error` — делает версию опубликованной, ставит ей `published_at`, если ещё не стоит; нет версии → `ErrNotFound`
  - `func (s *Store) UnpublishTemplate(ctx, slug string) error`

- [ ] **Step 1: Миграция.** `templates(slug text PK, published_version int, created_at timestamptz default now())`; `template_versions(slug text REFERENCES templates ON DELETE CASCADE, version int, source text NOT NULL, status text NOT NULL CHECK (status IN ('draft','review','reviewed')), reviewed_by uuid REFERENCES users ON DELETE SET NULL, reviewed_at timestamptz, created_by uuid REFERENCES users ON DELETE SET NULL, created_at timestamptz default now(), published_at timestamptz, PRIMARY KEY (slug, version))`; внешний ключ `templates(slug, published_version) → template_versions` не ставим (циклическая вставка), целостность держит `PublishTemplateVersion`.
- [ ] **Step 2: Падающие тесты** (`slug` в тестах уникальный: `t-<uuid8>`)
  - `TestSeedTemplateOnce`: первый `SeedTemplate` → `true`, версия 1 опубликована со статусом `draft`; второй с другим исходником → `false`, исходник версии 1 прежний, версий по-прежнему одна.
  - `TestSaveVersionIncrementsAndKeepsPublished`: после сева `SaveTemplateVersion` → версия 2, `draft`; `PublishedTemplateVersions` для этого `slug` всё ещё отдаёт версию 1.
  - `TestStatusReviewSetsWhoAndWhen`: `SetTemplateVersionStatus(…, "reviewed", actor)` → `ReviewedBy == actor`, `ReviewedAt != nil`; затем `"draft"` → оба `nil`.
  - `TestPublishAndUnpublish`: `PublishTemplateVersion(slug, 2)` → опубликованная 2, у версии 2 `PublishedAt != nil`; `UnpublishTemplate` → `slug` нет в `PublishedTemplateVersions`, но `GetTemplateVersion(slug, 1)` работает; публикация несуществующей версии → `ErrNotFound`.
- [ ] **Step 3: Запуск** `cd apps/api && TEST_DATABASE_URL=$DATABASE_URL go test ./internal/store/ -run 'Template|Seed|Publish|Status' -count=1` → FAIL (нет функций).
- [ ] **Step 4: Реализация** в `store/templates.go`; `SaveTemplateVersion` — в транзакции с `SELECT ... FOR UPDATE` строки шаблона, чтобы две параллельные записи не получили одинаковый номер.
- [ ] **Step 5: Запуск** → PASS; `make test` → ok.
- [ ] **Step 6: Коммит** `P8: template versions in the database`.

---

### Task 2: TemplateService (сев, реестр, кеш версий)

**Files:**
- Modify: `apps/api/internal/tmpl/load.go` (выделить `NewRegistry`)
- Create: `apps/api/internal/server/tplservice.go`, `apps/api/internal/server/tplservice_test.go`

**Interfaces:**
- Consumes: всё из задачи 1; `tmpl.Parse`, `tmpl.LoadDir`.
- Produces:
  - `func NewRegistry(ts []*Template) *Registry` (сортировка по `Order`, как в `LoadDir`; `LoadDir` использует её)
  - `type TemplateService struct` с методами:
    - `func NewTemplateService(st *store.Store, log *slog.Logger) *TemplateService`
    - `func (ts *TemplateService) Seed(ctx, dir string) (int, error)` — каждый `*.yaml` из `dir` через `SeedTemplate` (`reviewed` = `status: reviewed` в файле); возвращает число новых
    - `func (ts *TemplateService) Reload(ctx) error` — строит реестр из `PublishedTemplateVersions`; версия, не прошедшая `tmpl.Parse`, пропускается с `log.Error`
    - `func (ts *TemplateService) Published() *tmpl.Registry` — текущий реестр (никогда не `nil`)
    - `func (ts *TemplateService) Version(ctx, slug string, version int) (*tmpl.Template, error)` — любая сохранённая версия (для документов), кеш по `slug@version`; нет → `store.ErrNotFound`
    - `func (ts *TemplateService) PublicVersion(ctx, slug string, version int) (*tmpl.Template, error)` — то же, но только если у версии есть `published_at`, иначе `store.ErrNotFound`
  - Правило перекрытия: у шаблона из базы `Version`, `Status` (`reviewed` или `draft`; `review` показывается как `draft`) и `ReviewedAt` (`YYYY-MM-DD`) берутся из `TemplateVersion`.

- [ ] **Step 1: Падающие тесты** (`tplservice_test.go`, база `testutil.DB`)
  - `TestSeedFromRepoIsIdempotent`: `Seed(repo/templates)` → затем повторный `Seed` возвращает `0`; `Published().List()` содержит все 6 `slug` из каталога.
  - `TestGoldenFromDatabase`: для каждого шаблона из `Published()` рендер фикстуры `templates/testdata/<slug>.json` равен `templates/testdata/<slug>.golden.txt`.
  - `TestReloadPicksNewPublishedVersion`: `SaveTemplateVersion` (исходник `zaym.yaml` с заменённым `title`) + `PublishTemplateVersion` + `Reload` → `Published().Get("zaym")` отдаёт новый `title` и `Version == 2`; `Version(ctx, "zaym", 1)` отдаёт старый `title`. После теста вернуть публикацию версии 1 и `Reload`, чтобы не влиять на другие тесты.
  - `TestBrokenVersionIsSkipped`: шаблон с исходником `"slug: [oops"` засеян через `SeedTemplate` → `Reload` без ошибки, этого `slug` нет в реестре, остальные есть.
  - `TestPublicVersionHidesDrafts`: сохранённая неопубликованная версия → `PublicVersion` = `ErrNotFound`, `Version` = ok.
  - Между тестами база общая: тесты, меняющие публикацию, используют свои `slug` или восстанавливают состояние.
- [ ] **Step 2: Запуск** `go test ./internal/server/ -run 'Seed|Golden|Reload|Broken|PublicVersion' -count=1` → FAIL.
- [ ] **Step 3: Реализация.** Реестр в `atomic.Pointer[tmpl.Registry]`; кеш версий `sync.Map`.
- [ ] **Step 4: Запуск** → PASS; `make test` → ok (`TestGolden` в `tmpl` по файлам продолжает работать).
- [ ] **Step 5: Коммит** `P8: template service with seed, published registry and version cache`.

---

### Task 3: API работает через сервис и версию документа

**Files:**
- Modify: `apps/api/internal/server/server.go` (`Server.Templates` → `*TemplateService`; `New` вызывает `Seed(cfg.TemplatesDir)` и `Reload`), `templates.go`, `documents.go`, `parties.go` (`listDocuments`), `ai.go`
- Modify tests: `helpers_test.go` (`newTestServer` сеет и загружает через сервис), `templates_test.go` (на базе)
- Create: `apps/api/internal/server/versions_test.go`

**Interfaces:**
- Consumes: `TemplateService` (задача 2).
- Produces:
  - `GET /templates` и `GET /templates/{slug}` — только опубликованные; `GET /templates/{slug}?version=N` — через `PublicVersion` (никогда не публиковавшаяся версия → 404)
  - `POST /templates/{slug}/preview?version=N` — тот же доступ, что у `GET` с версией; без параметра — опубликованная
  - документы: `createDocument` берёт опубликованную версию; `getDocument`, `updateDocument`, `exportDocument` берут шаблон через `Version(doc.TemplateSlug, doc.TemplateVersion)`; нет версии → 409 «Шаблон документа больше не доступен»
  - `docContext` (ИИ) получает необязательное `templateVersion int`; `0` — опубликованная; ненулевая — через `PublicVersion`
  - `listDocuments` берёт название шаблона из версии документа

- [ ] **Step 1: Падающие тесты `versions_test.go`**
  - `TestOldDocumentKeepsItsVersion`: пользователь создаёт документ по `zaym` (версия 1); публикуется версия 2 с другим заголовком в теле (`title` блока `title` → `ДОГОВОР ЗАЙМА (ред. 2)`); `GET /documents/{id}` → `templateVersion == 1`; экспорт DOCX содержит `ДОГОВОР ЗАЙМА`, но не `ред. 2`; новый документ → `templateVersion == 2`. В конце вернуть публикацию версии 1.
  - `TestDraftVersionNotPublic`: сохранённая, но не опубликованная версия → `GET /templates/zaym?version=<её номер>` = 404, `POST …/preview?version=<её номер>` = 404; опубликованная раньше версия 1 → 200.
  - `TestUnpublishedHiddenButDocumentsWork`: документ по шаблону с отдельным `slug` (засеять копию `doverennost.yaml` под `slug: dov-<uuid8>`), затем `UnpublishTemplate` + `Reload` → `GET /templates` не содержит `slug`, `GET /templates/<slug>` = 404, экспорт документа = 200.
  - `TestDocumentWithMissingVersion`: документ, у которого в базе `template_version = 999` (обновить SQL напрямую) → `GET /documents/{id}/export` = 409 с текстом «Шаблон документа больше не доступен».
- [ ] **Step 2: Запуск** `go test ./internal/server/ -run 'OldDocument|DraftVersion|Unpublished|MissingVersion' -count=1` → FAIL.
- [ ] **Step 3: Реализация** во всех местах из списка файлов; `newTestServer` использует ту же базу, сев идемпотентен.
- [ ] **Step 4: Запуск** → PASS; `make test`, `make lint` → ok.
- [ ] **Step 5: Коммит** `P8: documents render in their own template version`.

---

### Task 4: Конструктор открывает документ в его версии

**Files:**
- Modify: `apps/web/src/components/constructor/Constructor.tsx`, `useDocument.ts`, `AIPanel.tsx`, `apps/web/src/app/(app)/c/[slug]/page.tsx`
- Create: `apps/web/src/components/constructor/ConstructorLoader.tsx`, `apps/web/src/lib/template.test.ts` (дополнить)

**Interfaces:**
- Consumes: API из задачи 3.
- Produces:
  - `SavedDoc` получает `templateVersion: number`
  - `function needsVersion(t: Template, doc?: { templateVersion: number }): number | null` в `lib/template.ts` — номер версии, которую надо загрузить, или `null`, если подходит переданный шаблон
  - `ConstructorLoader` (клиентский): при `docId` загружает документ, при несовпадении версии загружает `/templates/{slug}?version=N` и рендерит `Constructor` с этим шаблоном; иначе рендерит сразу. Ошибка загрузки → тот же экран «Документ не открылся», что сейчас.
  - превью и ИИ передают `templateVersion` (превью — параметром `?version=`, ИИ — полем `docContext`)
  - баннер над листом, если версия документа старее опубликованной: «Документ составлен по предыдущей редакции шаблона (версия N).»

- [ ] **Step 1: Падающий тест** в `template.test.ts`: `needsVersion({version:2}, {templateVersion:1}) === 1`; `needsVersion({version:2}, {templateVersion:2}) === null`; `needsVersion({version:2}, undefined) === null`.
- [ ] **Step 2: Запуск** `npm test` → FAIL. **Step 3:** реализация `needsVersion`, `ConstructorLoader`, проводка версии в превью и ИИ, баннер.
- [ ] **Step 4: Проверка:** `npm test`, `make lint` зелёные; вручную: сохранить документ, опубликовать версию 2 через SQL в `docker compose exec postgres psql` (вставить строку в `template_versions` и обновить `templates.published_version`), перезапустить API (реестр перечитывается при старте, HTTP-публикация появится в P9), открыть документ → лист по версии 1 и баннер; новый документ → версия 2; вернуть публикацию версии 1.
- [ ] **Step 5: Коммит** `P8: constructor opens documents in their template version`.

---

### Task 5: Полная проверка и документация

**Files:**
- Modify: `STATUS.md`, `docs/04-architecture.md` (раздел «Шаблоны в базе»)

- [ ] **Step 1:** `make test`, `make lint`, `make e2e` (при `make dev`) → всё зелёное, включая старые сценарии.
- [ ] **Step 2:** в `docs/04-architecture.md` 4–6 строк: таблицы, правило «база — источник истины после сева», перекрытие `version/status/reviewed_at`, кеш и `Reload`; запись этапа в `STATUS.md`.
- [ ] **Step 3: Коммит** `P8: docs`. Отметить P8 `[x]` в `private/10-plan-production.md`.
