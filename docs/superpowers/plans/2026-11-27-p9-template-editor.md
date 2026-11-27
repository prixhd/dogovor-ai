# P9. Редактор шаблонов: план реализации

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** юрист без программиста создаёт или копирует шаблон, правит текст с подсказками, видит живой предпросмотр и ошибки на русском с номером строки, отмечает «Проверено»; администратор публикует, и шаблон появляется в каталоге.

**Architecture:** все действия идут через новые маршруты `/admin/templates/*` (роли `lawyer` и `admin`; публикация только `admin`), каждое пишется в журнал. Проверка шаблона — функция `tmpl.Diagnose`, которая возвращает список ошибок на русском с номерами строк; её же использует предпросмотр. На сайте исходник YAML делится на «описание» (форма) и «текст шаблона» (редактор CodeMirror) чистыми функциями `splitSource`/`joinSource`; на сервер всегда уходит один YAML. Перед публикациями закрываются условия из P8: `Reload` по одному, сброс кеша версии при смене статуса, страницы шаблонов на сайте без кеша Next.

**Tech Stack:** Go (chi, pgx, yaml.v3), Next.js 15, `@uiw/react-codemirror` + `@codemirror/lang-yaml`, Vitest, Playwright.

**Spec:** `private/10-plan-production.md`, этап P9 (локальный файл). Зависит от P7 (роли, журнал) и P8 (версии в базе, ветка `p8-templates`).

## Global Constraints

- Список шаблонов: поиск, статус, кнопки «Создать», «Дублировать», «Снять с публикации».
- Редактор: форма метаданных (название, категория, описание, ключевые слова, минуты); текст шаблона в редакторе с подсветкой (CodeMirror); кнопки «Вставить поле», «Вставить условие», «Вставить пункт»; справа живой предпросмотр с тестовыми данными, которые можно менять.
- Проверка при сохранении: ошибки на русском с номером строки (пример из спецификации: «поле employer.inn не объявлено»). Ссылки на статьи проверяются по `knowledge/` с предупреждением (не ошибкой).
- Публикация: юрист отмечает «Проверено» (сохраняется кто и когда), администратор публикует.
- Инструкция `docs/template-guide.md` для Артёма.
- Готово, когда e2e: юрист копирует шаблон, меняет пункт, видит предпросмотр, отмечает «проверено», администратор публикует, шаблон появляется в каталоге.
- Условия из P8: `Reload` строго по одному; при смене статуса сбрасывается кеш версии; после публикации или снятия сайт сразу показывает новое состояние.
- Шаблон с ошибками сохранить нельзя (ответ 422 со списком ошибок); с предупреждениями — можно.
- `slug` в тексте шаблона должен совпадать с адресом; поменять `slug` у существующего шаблона нельзя (только «Дублировать» под новым).
- Не выставлять статус «проверен юристом» за пользователя: только по нажатию юриста (`CLAUDE.md`).
- После каждой задачи `make test`, `make lint` зелёные, коммит `P9: <суть>`.

## Review Focus

1. **Юрист публикует сам** или редактор статей лезет в шаблоны. Ожидание: публикация и снятие — 404 для `lawyer`; все маршруты `/admin/templates/*` — 404 для `editor` и `user`. Тест в задаче 3.
2. **Сохранение текста с чужим `slug`** (подменили `slug:` в YAML) перезаписывает другой шаблон. Ожидание: 422 «slug в тексте должен быть …». Тест в задаче 3.
3. **Отметка «Проверено» у старой версии**, а опубликована другая: на сайте пометка не меняется. Ожидание: статус относится к конкретной версии; после смены статуса опубликованной версии каталог сразу показывает новый статус (кеш сброшен, `Reload`). Тест в задаче 3.
4. **Огромный или бинарный текст** в сохранение. Ожидание: тело запроса ограничено (1 МиБ, общий лимит `httpx.Decode`), исходник больше 200 КБ — 422 «Слишком длинный шаблон». Тест в задаче 3.
5. **Ошибка YAML без номера строки** (`yaml: line 12: …`) или ошибка поля без строки. Ожидание: у каждой ошибки есть номер строки, если его можно определить по `id:` в тексте; иначе строка 0 и сообщение всё равно на русском. Тест в задаче 1.

---

## File Structure

| Файл | Ответственность |
|---|---|
| `apps/api/internal/tmpl/diagnose.go` (+ `_test.go`) | `Diagnose`: ошибки шаблона на русском с номерами строк |
| `apps/api/internal/tmpl/validate.go` (изменить) | сообщения на русском + id для поиска строки |
| `apps/api/internal/server/tplservice.go` (изменить) | мьютекс `Reload`, `Invalidate` |
| `apps/api/internal/store/templates.go` (изменить) | список шаблонов для админки |
| `apps/api/internal/server/admin_templates.go` (+ `_test.go`) | маршруты редактора |
| `apps/web/src/lib/templateSource.ts` (+ `.test.ts`) | `splitSource`, `joinSource`, вставки |
| `apps/web/src/app/(admin)/admin/templates/**` | список, создание, редактор |
| `apps/web/src/components/admin/template-editor/*` | форма, CodeMirror, предпросмотр, ошибки |
| `docs/template-guide.md` | инструкция для юриста |
| `apps/web/e2e/templates.spec.ts` | e2e сценарий из спецификации |

---

### Task 1: Диагностика шаблона на русском с номерами строк

**Files:**
- Create: `apps/api/internal/tmpl/diagnose.go`, `apps/api/internal/tmpl/diagnose_test.go`
- Modify: `apps/api/internal/tmpl/validate.go`

**Interfaces:**
- Produces:
  - `type Diagnostic struct { Line int \`json:"line"\`; Message string \`json:"message"\`; Warning bool \`json:"warning,omitempty"\` }`
  - `func Diagnose(source []byte) (*Template, []Diagnostic)` — шаблон (`nil`, если не разобрался) и все ошибки; ошибки YAML (`yaml: line N: …`, неизвестные ключи) переводятся: «Строка N: ошибка разметки: …», «Неизвестный ключ «X»»
  - `Validate` возвращает ошибки типа `*ValidationError{Ref string; Message string}` (через `errors.Join`), где `Message` по-русски, а `Ref` — id поля, блока, роли или шага для поиска строки (`id: <ref>` или `- <ref>` в тексте, первое вхождение)
  - Тексты (ровно такие): «поле %s не объявлено» (плейсхолдер или условие ссылается на неизвестное поле), «поле %s: неизвестный тип %q», «повторяется id поля %s», «у поля %s нет подписи (label)», «поле %s: неизвестная роль %s», «у списка %s нет вариантов (options)», «пункт %s: неизвестный стиль %q», «повторяется или пустой id пункта %q», «пункт %s: неизвестный фильтр %q», «пункт %s: ошибка в {{…}}», «slug %q: только латиница в нижнем регистре, цифры и дефис», «нужны название (title) и категория (category)», «шаг %s: неизвестная роль %s», «повторяется роль %s», «статус %q: допустимы draft или reviewed», «у проверенного шаблона нужна дата reviewed_at», «version должна быть не меньше 1»
  - Предупреждения (не мешают сохранению) добавляет вызывающий код (задача 3).

- [ ] **Step 1: Падающие тесты `diagnose_test.go`**
  - `TestDiagnoseUnknownFieldHasLine`: исходник `trudovoy-dogovor.yaml` из репозитория, где в тексте пункта `subject-1` `{{position}}` заменён на `{{employer.innn}}` → одна ошибка с `Message == "поле employer.innn не объявлено"` и `Line` равен номеру строки, где стоит `id: subject-1`.
  - `TestDiagnoseYAMLSyntax`: `"slug: x\nsteps: [\n"` → ошибка с `Line > 0` и текстом, начинающимся с «Строка».
  - `TestDiagnoseUnknownKey`: исходник с лишним ключом верхнего уровня `colour: red` → ошибка содержит «Неизвестный ключ «colour»» и номер его строки.
  - `TestDiagnoseValidTemplate`: каждый из 6 шаблонов репозитория → `Diagnose` без ошибок и `Template != nil`.
  - `TestValidateMessagesRussian`: существующие случаи `TestValidateErrors` остаются ошибками; для «unknown field in body» текст — «поле nope не объявлено».
- [ ] **Step 2: Запуск** `cd apps/api && go test ./internal/tmpl/ -run 'Diagnose|ValidateMessages' -count=1` → FAIL.
- [ ] **Step 3: Реализация.** Перевести `add(...)` в `Validate` на `ValidationError`; `Diagnose` = декодирование (с переводом ошибок `yaml.v3`, номер строки из текста ошибки) + `Validate` + поиск строки по `Ref`.
- [ ] **Step 4: Запуск** → PASS; `go test ./...` → все пакеты ok.
- [ ] **Step 5: Коммит** `P9: template diagnostics in Russian with line numbers`.

---

### Task 2: Сервис и хранилище готовы к публикациям

**Files:**
- Modify: `apps/api/internal/server/tplservice.go`, `tplservice_test.go`, `apps/api/internal/store/templates.go`, `templates_test.go`
- Modify: `apps/web/src/app/(app)/c/[slug]/page.tsx`, `apps/web/src/lib/catalog.ts`

**Interfaces:**
- Produces:
  - `func (ts *TemplateService) Invalidate(slug string, version int)` — убирает версию из кеша
  - `Reload` защищён `sync.Mutex` (одновременно выполняется один)
  - `type TemplateRow struct { Slug string; Title string /*из последней версии*/; PublishedVersion *int; LatestVersion int; LatestStatus string; UpdatedAt time.Time }`; `func (s *Store) ListTemplatesAdmin(ctx) ([]TemplateRow, error)` (сортировка по `slug`)
  - `func (s *Store) ListTemplateVersions(ctx, slug string) ([]TemplateVersion, error)` — новые сверху, без `Source`
  - `func (s *Store) TemplateExists(ctx, slug string) (bool, error)`
  - Сайт: `fetchTemplate` и `fetchCatalog` с `cache: "no-store"` (API держит реестр в памяти, запрос дешёвый; снятие и публикация видны сразу).
- Title в `ListTemplatesAdmin` — значение `title:` из исходника последней версии; если не разобрался, пустая строка (вычисляет сервер, задача 3; хранилище отдаёт исходник последней версии полем `LatestSource`).

- [ ] **Step 1: Падающие тесты**
  - store `TestListTemplatesAdmin`: у тестового шаблона (`tplSlug`) после сева и `SaveTemplateVersion` → строка с `LatestVersion == 2`, `LatestStatus == "draft"`, `*PublishedVersion == 1`.
  - store `TestListTemplateVersions`: две версии → порядок `2, 1`, `Source` пустой.
  - server `TestInvalidateDropsCachedVersion`: шаблон через `testTemplate`; `Version(slug,1)` (в кеш), затем `SetTemplateVersionStatus(reviewed)` + `Invalidate` → `Version(slug,1).Status == "reviewed"`.
  - server `TestReloadConcurrent`: 20 горутин `Reload` при `go test -race` без гонок, реестр не пуст.
- [ ] **Step 2: Запуск** `go test -race ./internal/store/ ./internal/server/ -run 'ListTemplates|Invalidate|ReloadConcurrent' -count=1` → FAIL.
- [ ] **Step 3: Реализация** + `cache: "no-store"` в двух местах на сайте.
- [ ] **Step 4: Запуск** → PASS; `make test`, `make lint` → ok.
- [ ] **Step 5: Коммит** `P9: serialized reload, cache invalidation, admin template queries`.

---

### Task 3: API редактора

**Files:**
- Create: `apps/api/internal/server/admin_templates.go`, `apps/api/internal/server/admin_templates_test.go`
- Modify: `apps/api/internal/server/server.go`

**Interfaces:**
- Consumes: задачи 1–2, `requireRole`, `s.audit`-подобная запись (как в P7: внутри обработчика после успешной операции через `s.Store.AddAudit`).
- Produces (все внутри группы `withSession, csrfProtect`):
  - роли `lawyer` и `admin`:
    - `GET /admin/templates` → `{"templates": [TemplateRow с title]}`
    - `GET /admin/templates/{slug}` → `{"slug", "publishedVersion", "versions": [...], "source": <исходник последней версии>}`
    - `GET /admin/templates/{slug}/versions/{v}` → `{"version": TemplateVersion}` (с `source`)
    - `POST /admin/templates/check` тело `{"source": string, "data"?: object}` → `{"diagnostics": [Diagnostic], "template"?: Template, "document"?: Document, "dataErrors"?: map}`; предупреждения о статьях: каждая ссылка «ст. N ТК/ГК РФ» в тексте пунктов, которой нет в `knowledge/` → `Diagnostic{Warning: true, Message: "ст. N … нет в базе норм: проверьте ссылку"}`
    - `POST /admin/templates` тело `{"source"}` → создаёт новый шаблон (версия 1, не опубликован); `slug` берётся из текста; уже существует → 409 «Шаблон с таким slug уже есть»
    - `POST /admin/templates/{slug}/versions` тело `{"source"}` → новая версия; `slug` в тексте ≠ адрес → 422 «slug в тексте должен быть «{slug}»»
    - `POST /admin/templates/{slug}/duplicate` тело `{"slug": новый}` → копия текста последней версии с заменой `slug:` как новый шаблон
    - `POST /admin/templates/{slug}/versions/{v}/status` тело `{"status": "draft"|"review"|"reviewed"}` → `Invalidate` + `Reload`
  - только `admin`:
    - `POST /admin/templates/{slug}/publish` тело `{"version"}` → `Reload`
    - `POST /admin/templates/{slug}/unpublish` → `Reload`
  - Ошибки проверки при сохранении → 422 `{"error":"invalid_template","message":"В шаблоне есть ошибки","diagnostics":[...]}`; исходник > 200 000 байт → 422 «Слишком длинный шаблон».
  - Журнал: `template.create`, `template.save` (`{"version"}`), `template.duplicate` (`{"from"}`), `template.status` (`{"version","status"}`), `template.publish` (`{"version"}`), `template.unpublish`; `target` — `slug`.
  - Публиковать разрешено любую версию (на сайте непроверенный шаблон помечен «черновик»); интерфейс предупреждает, если версия не проверена.

- [ ] **Step 1: Падающие тесты `admin_templates_test.go`** (шаблоны через `testTemplate`; роли через `asRole` из P7)
  - `TestTemplateRoutesAccess`: для `user` и `editor` все маршруты → 404; для `lawyer` `publish` и `unpublish` → 404, а `GET /admin/templates` → 200.
  - `TestCheckReturnsLineAndPreview`: `check` с ошибочным плейсхолдером → `diagnostics[0].line > 0`, текст «поле … не объявлено»; с корректным текстом и `data` из фикстуры → `document` есть, ошибок нет; текст со ссылкой «статья 999 ГК РФ» → предупреждение `warning: true`.
  - `TestSaveRejectsErrorsAndForeignSlug`: ошибочный текст → 422 с `diagnostics`; текст с `slug: zaym` в адрес тестового шаблона → 422 «slug в тексте должен быть»; > 200 000 байт → 422 «Слишком длинный шаблон».
  - `TestLawyerFlowPublishedByAdmin`: юрист дублирует тестовый шаблон под новым `slug`, сохраняет версию 2 с изменённым пунктом, ставит `reviewed` → у версии `reviewedBy` = юрист; публикация юристом → 404; админ публикует версию 2 → `GET /templates` содержит новый `slug` со `status: "reviewed"`; `GET /admin/audit` содержит `template.duplicate`, `template.save`, `template.status`, `template.publish`. Удалить созданный `slug` в `t.Cleanup`.
  - `TestStatusChangeOnPublishedVersionShowsAtOnce`: тестовый шаблон опубликован с `draft`; юрист ставит `reviewed` той же версии → `GET /templates/{slug}` сразу отдаёт `status: "reviewed"`.
  - `TestCreateConflict`: `POST /admin/templates` с текстом существующего `slug` → 409.
- [ ] **Step 2: Запуск** `go test ./internal/server/ -run 'TemplateRoutes|Check|SaveRejects|LawyerFlow|StatusChange|CreateConflict' -count=1` → FAIL.
- [ ] **Step 3: Реализация.**
- [ ] **Step 4: Запуск** → PASS; `make test`, `make lint` → ok.
- [ ] **Step 5: Коммит** `P9: template editor API (versions, review, publish, audit)`.

---

### Task 4: Разделение исходника на описание и текст

**Files:**
- Create: `apps/web/src/lib/templateSource.ts`, `apps/web/src/lib/templateSource.test.ts`

**Interfaces:**
- Produces:
  - `type TemplateMeta = { slug: string; title: string; category: string; description: string; keywords: string[]; minutes: number; order: number }`
  - `splitSource(src: string): { meta: TemplateMeta; body: string }` — строки верхнего уровня `slug, version, order, title, category, description, status, reviewed_at, minutes, keywords` (ключ с нулевым отступом и все строки продолжения до следующего ключа с нулевым отступом) уходят в `meta` (`version`, `status`, `reviewed_at` отбрасываются — их ведёт база); остальное (роли, шаги, тело) — в `body` без изменений
  - `joinSource(meta: TemplateMeta, body: string): string` — описание в начале, строки значений в JSON-кавычках (валидный YAML), затем `body`
  - `insertAt(text: string, pos: number, snippet: string): { text: string; cursor: number }`
  - сниппеты: `fieldSnippet(id) = "{{" + id + "}}"`, `conditionSnippet(id) = "{{#if " + id + "}}текст{{/if}}"`, `clauseSnippet(n) = "  - { id: clause-" + n + ", style: clause, text: \"Текст нового пункта\" }"`
  - `declaredFields(body: string): string[]` — все `id:` внутри раздела `steps:` (для выпадающего списка «Вставить поле»)

- [ ] **Step 1: Падающие тесты**
  - `splitSource` на исходнике `zaym.yaml` (прочитать файлом из репозитория в тесте через `fs`): `meta.title === "Договор займа с распиской"`, `meta.keywords` содержит `"расписка"`, `body` начинается с `roles:` и содержит `body:`; в `body` нет строк `title:`/`status:` нулевого отступа.
  - `joinSource(splitSource(src).meta, splitSource(src).body)` → снова разбирается `splitSource` в те же `meta` и `body` (круговой тест для всех 6 файлов).
  - Многострочное описание (`description: >-` с продолжением) уходит в `meta.description` целиком.
  - `insertAt("ab", 1, "X")` → `{ text: "aXb", cursor: 2 }`.
  - `declaredFields` для `zaym` содержит `"lender.name"` и `"amount"` и не содержит `"title"` (id блока).
- [ ] **Step 2: Запуск** `cd apps/web && npm test` → FAIL. **Step 3:** реализация. **Step 4:** PASS.
- [ ] **Step 5: Коммит** `P9: split template source into description and text`.

---

### Task 5: Страницы редактора в админке

**Files:**
- Create: `apps/web/src/app/(admin)/admin/templates/page.tsx`, `.../templates/new/page.tsx`, `.../templates/[slug]/page.tsx`
- Create: `apps/web/src/components/admin/template-editor/{TemplateEditor,MetaForm,SourceEditor,PreviewPane,Diagnostics}.tsx`
- Modify: `apps/web/src/lib/roles.ts` (`readySections` + `templates`), `roles.test.ts` (`adminHome("lawyer") === "/admin/templates"`), `apps/web/package.json` (CodeMirror)

**Interfaces:**
- Consumes: API задачи 3, функции задачи 4, `DocSheet`, `FieldInput` из конструктора.
- Produces (поведение):
  - **Список** `/admin/templates`: поиск по `slug` и названию, таблица (название, `slug`, опубликованная версия или «не опубликован», последняя версия и её статус тегом: черновик / на проверке / проверен), кнопки «Создать», «Дублировать» (модалка с новым `slug`, проверка `^[a-z0-9-]+$`), «Снять с публикации» (только админ, с подтверждением).
  - **Создание** `/admin/templates/new`: выбор «на основе шаблона» (список опубликованных) или «пустой» (минимальный корректный шаблон с одним шагом, одним полем и двумя пунктами); `slug` вводится; создаётся через `POST /admin/templates`, переход в редактор.
  - **Редактор** `/admin/templates/{slug}`: слева вкладки «Описание» (форма `MetaForm`: название, категория из списка `categories`, описание, ключевые слова через запятую, минуты) и «Текст шаблона» (`SourceEditor` на CodeMirror с YAML-подсветкой, номерами строк, панель «Вставить поле» (выпадающий список из `declaredFields`), «Вставить условие», «Вставить пункт»); справа `PreviewPane` — лист `DocSheet` и форма тестовых данных (поля из `template` ответа `check`, `FieldInput`); под редактором `Diagnostics` — список ошибок и предупреждений, клик переводит курсор на строку.
  - `check` вызывается через 500 мс после остановки ввода; кнопка «Сохранить версию» неактивна, пока есть ошибки.
  - Шапка редактора: выбор версии (просмотр старых — только чтение), статус выбранной версии, кнопки «На проверку», «Проверено» (юрист и админ), «Опубликовать эту версию» (админ; если версия не проверена — подтверждение «Версия не проверена юристом. Опубликовать с пометкой «черновик»?»), «Снять с публикации» (админ).
  - Все действия — тосты с текстом ответа API; несохранённые правки — предупреждение при уходе со страницы (`beforeunload`).
- [ ] **Step 1: Падающий тест** `roles.test.ts`: `adminHome("lawyer") === "/admin/templates"`, `canSee("lawyer","templates")` по-прежнему true. **Step 2:** FAIL. **Step 3:** `readySections` + страницы.
- [ ] **Step 4: Проверка:** `npm test`, `make lint` зелёные; в браузере (1440 и 768 px) юрист открывает `zaym`, видит предпросмотр, вставляет поле, ошибка показывает строку, сохранение версии проходит; без горизонтального скролла.
- [ ] **Step 5: Коммит** `P9: template editor UI`.

---

### Task 6: e2e, инструкция и документация

**Files:**
- Create: `apps/web/e2e/templates.spec.ts`, `docs/template-guide.md`
- Modify: `README.md` (раздел «Админка»: юрист и шаблоны), `STATUS.md`

- [ ] **Step 1: e2e `templates.spec.ts`** (юрист и админ создаются как в `admin.spec.ts` через `go run ./cmd/admin`):
  - юрист: «Админка» ведёт на `/admin/templates`; «Дублировать» `zaym` под `zaym-e2e-<stamp>`; в «Тексте шаблона» меняет текст пункта `subject-1`, лист предпросмотра показывает новый текст; «Сохранить версию» → тост; «Проверено» → статус «проверен»; кнопки «Опубликовать» нет;
  - админ: открывает тот же шаблон, «Опубликовать эту версию» → тост; `/catalog` показывает новый шаблон без пометки «черновик»;
  - в конце админ снимает шаблон с публикации (каталог его не показывает).
- [ ] **Step 2: `docs/template-guide.md`** (для юриста, простым языком): как устроен шаблон (описание, роли, шаги и поля, тело из пунктов), типы полей с примерами, `{{поле}}` и фильтры `date`/`money`/`num`/`lower`/`upper`, условия `show_if` и `{{#if}}`, как начать с копии, как читать ошибки, порядок «сохранить → на проверку → проверено → администратор публикует», частые ошибки.
- [ ] **Step 3: Запуск** `make test`, `make lint`, `make e2e` → всё зелёное. README и STATUS обновить.
- [ ] **Step 4: Коммит** `P9: template editor e2e and guide`. Отметить P9 `[x]` в `private/10-plan-production.md`.
