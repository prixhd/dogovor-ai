# Правки Алика, этап 3: госпошлина в чате — план

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** чат ИИ называет госпошлину по калькулятору и показывает карточку расчёта.

**Architecture:** шкала и разбор вопроса — Go `calc`; чат добавляет `<duty>` в промпт и `duty` в событие `done`; сайт рисует карточку и открывает калькулятор с подставленными данными.

**Tech Stack:** Go (chi), Next.js 15, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-05-ali-edits-4-duty-chat-design.md`

## Global Constraints
- Суммы и тексты формул в Go и `duty.ts` совпадают: общие примеры `apps/api/internal/calc/testdata/duty-cases.json` (снимок проверенного `duty.ts`).
- В логи не пишем вопрос и цену иска. Модель сумму не считает.
- Ссылка калькулятора: `/calculator?tab=duty&amount=<целое>&court=<general|arbitration>&kind=<claim|order>`.

## Review Focus
1. Числа, которые не цена: «ст. 333.19», «2024 год», «пункт 3», телефон — карточки нет (тест в Task 1).
2. Цена в следующем сообщении после вопроса ИИ «какая цена иска?» — карточка (тест в Task 2).
3. Отказ по теме («не по теме») и вопрос о пошлине: проверка темы не ломается, вопрос о пошлине не считается «не по теме» (тест в Task 2).
4. Огромная или дробная цена («1,5 млн», «5 млрд») — без переполнения, как в калькуляторе.
5. Неверные параметры калькулятора в адресе (`amount=-5`, `court=x`) — значения по умолчанию, без ошибки (тест в Task 3).

---

### Task 1: шкала и разбор в Go
**Files:** создать `apps/api/internal/calc/duty.go`, `duty_test.go`.
**Produces:** `StateDuty(court, kind string, amount float64) (DutyResult, error)`; `DutyResult{Duty int64; Article, Formula string}`; `ParseDutyQuestion(userTexts []string) (DutyQuery, bool)`; `DutyQuery{Amount float64; Court string /* "" = не назван */; Kind string; HasAmount bool}`; `(DutyQuery) Results() []DutyCourtResult`; `DutyCourtResult{Court, Label string; DutyResult}`; `(DutyQuery) CalculatorHref() string`.
- [ ] Тесты: все примеры из JSON; разбор: «Какая госпошлина за иск на 500 000 рублей?» → 500000, суд не назван; «1,5 млн в арбитраж» → 1500000, arbitration; «300 тыс. судебный приказ» → order; «пошлина по ст. 333.19 в 2024 году» → признак есть, цены нет; без «пошлин» — false; цена из последнего сообщения с ценой.
- [ ] FAIL → реализация → PASS → коммит.

### Task 2: чат
**Files:** `apps/api/internal/server/ai.go`, `apps/api/internal/ai/stub.go`; тест `apps/api/internal/server/ai_duty_test.go`.
- [ ] Тесты: вопрос с ценой → в промпте `<duty>` с «15 000 ₽» и «30 000 ₽», в `done` — `"duty":{` с обеими суммами и ссылкой; без цены → в промпте указание спросить цену, `duty` нет; цена во втором сообщении → `duty`; вопрос не о пошлине → нет ни `<duty>`, ни `duty`; демо-ответ называет сумму из `<duty>`.
- [ ] FAIL → реализация → PASS → коммит.

### Task 3: сайт
**Files:** `src/components/ai/ChatThread.tsx`, `src/components/ai/PublicChat.tsx`, `src/components/calculator/DutyCalculator.tsx`, `CalculatorTabs`, `src/app/(site)/calculator/page.tsx`, `src/lib/duty.ts` (`dutyParams`); тесты `src/lib/duty.test.ts`, `e2e/ai-section.spec.ts`.
- [ ] Тесты: Vitest — общие примеры JSON для `stateDuty`; `dutyParams` (верные и неверные значения). e2e — вопрос о пошлине на `/ai`: карточка «Госпошлина» с 15 000 ₽ и 30 000 ₽; «Открыть калькулятор» → поле цены 500 000.
- [ ] FAIL → реализация → PASS; полный прогон; `docs/decisions.md`, `STATUS.md`, план правок Алика; коммит.
