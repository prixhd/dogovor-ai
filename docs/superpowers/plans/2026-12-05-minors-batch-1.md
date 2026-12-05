# Мелочи, партия 1 — план

> Исполнение: inline (superpowers:executing-plans), TDD на каждый шаг.

**Goal:** закрыть группы 1–2 разбора мелочей (документы, интерфейс, сервер, выкладка).
**Spec:** `docs/superpowers/specs/2026-12-05-minors-batch-1-design.md` (номера пунктов ниже — из неё).

## Global Constraints
- Тексты интерфейса — русские, код и комментарии — английские. Шаблоны остаются `draft`.
- В журнал — без ПДн и текстов. Тесты Go — только `dogovor_test`.

## Review Focus
1. Согласование: 1, 2, 5, 11, 12, 21, 22, 25, 101, 111 и пустое поле; «дней» внутри другого слова не трогается.
2. Политика с одним выбранным пунктом и со всеми выключенными.
3. Подтверждение реквизитов со старым `checkedAt` и без него.
4. Повтор Telegram не должен слать дважды при успехе второй попытки.
5. `envval` с `=` внутри значения и с `#` внутри кавычек.

### Task 1: согласование в рендере (п. 1) — готово
`apps/api/internal/tmpl/render.go`, `format.go`; тест `render_test.go` `TestDaysAgreeWithNumber`.

### Task 2: шаблоны (пп. 2–4) — готово
`templates/politika-pd.yaml`, `soglasie-pd.yaml`, `polzovatelskoe-soglashenie.yaml`; golden-тесты `templates/testdata`; тесты `TestPolicyDataListPunctuation`, `TestConsentDataList`, `TestAgreementBlankAddresses`.

### Task 3: сервер — аудит, отмена, support_off (пп. 9, 10, 14) — готово
`lawyer.go`, `auth.go`; тесты `TestLawyerDeleteAudited`, `TestFailOnCanceledIsQuiet`, `TestLawyerCreateRefusedWhenSupportOff`.

### Task 4: реквизиты (п. 11) — готово
`calc/requisites.go`, `store/requisites.go`, `server/requisites.go`, `requisites_check.go`, админка `duty-requisites/page.tsx`; тесты `TestConfirmRequisitesStale`, `TestSaveCheckSkipsAfterConfirm`, `TestNextStateKBKSwap`.

### Task 5: Telegram (п. 12) — готово
`errtrack/errtrack.go`; тест `TestTelegramThreadRetries`.

### Task 6: загрузки (п. 13) — готово
`server/articles.go`; тест `TestUploadsRateLimited`.

### Task 7: envval (п. 15) — готово
`infra/lib/envval.sh`, `infra/deploy.sh`, `infra/tests/envval_test.sh`, `Makefile`, `.github/workflows/ci.yml`.

### Task 8: сайт — квитанция, виджет, набор (пп. 5, 6, 8) — готово
`DutySlip.tsx`, `globals.css`, `SupportWidget.tsx`, `lib/support.ts`, `lib/lawyer.ts`, страницы обращений, `lawyer_admin.go` (письмо), `SitePack.tsx`, `CatalogView.tsx`; тесты Vitest `support.test.ts`, `lawyer.test.ts`; e2e `calculator.spec.ts` (одна страница PDF), `catalog`/`site-pack` (фокус).

### Task 9: конструктор (п. 7) — готово
`lib/edits.ts`, `AIPanel.tsx`, `Constructor.tsx`; Vitest `edits.test.ts` (`undoBlock` порядок, `stillApplied`, `retarget`); e2e подтверждение и фокус.

### Task 10: проверки, ревью, документы — готово
Полные проверки, ревью Opus, исправления, `decisions.md`, `STATUS.md`, мелочи — из списка убрать сделанные.
