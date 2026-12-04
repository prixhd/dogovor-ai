# Правки Алика, этап 1: тексты и чистка — план

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** новые тексты главной, вопросы о нормах убраны с сайта, у ИИ-проверки — оговорка о юристе.

**Architecture:** правки текстов и удаление вкладок в существующих компонентах Next.js; сервер не меняется. Компонентных тестов в проекте нет (Vitest — только `src/lib`), поэтому поведение интерфейса проверяют e2e (Playwright), а тексты-константы — Vitest.

**Tech Stack:** Next.js 15, TypeScript, Tailwind, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-04-ali-edits-2-texts-design.md`

## Global Constraints
- Заголовок ровно: «Конструктор юридических документов». Подзаголовок ровно: «Объясните ИИ, какую задачу хотите решить. ИИ поможет выбрать шаблон и составит необходимый вам документ.»
- Оговорка ровно: «ИИ может ошибаться и пропустить риски. Для надёжной проверки обратитесь к юристу.»
- Язык интерфейса русский, код и комментарии английские. Не заявлять соответствие закону. Метаданные — только правдивые.

## Review Focus
1. Ссылки на удалённые места: `?tab=chat` в конструкторе, `/account/chat` из истории ИИ, писем, e2e — не должны вести в пустоту (редирект или удаление ссылок).
2. Передача вопроса с главной (`HeroAsk` → `/ai?q=`) по-прежнему открывает «Подобрать документ» с вопросом — новые примеры не ломают путь.
3. История ИИ (`HistoryList`) открывает старые диалоги о нормах в `/ai`, а не в удалённом кабинетном чате.
4. Тексты главной в `metadata`, JSON-LD и `opengraph` совпадают с новым заголовком, нет «5 минут».
5. Тёмная и светлая тема, ширина 375 px: новый подзаголовок длиннее старого — не ломает первый экран.

---

### Task 1: тексты главной и хвост «5 минут»

**Files:** Modify `src/app/(site)/page.tsx` (h1, подзаголовок, `metadata`), страница `/ui` (найти «5 минут»); Test `e2e/home.spec.ts`.

- [ ] **Step 1:** в `home.spec.ts` тест `home: title and subtitle from the owner`: h1 = заголовок из Global Constraints, есть текст подзаголовка; на `/` и `/ui` нет «5 минут».
- [ ] **Step 2:** `npx playwright test e2e/home.spec.ts -g "title and subtitle"` — FAIL (старый заголовок).
- [ ] **Step 3:** заменить тексты; `metadata.title/description` главной согласовать (без «5 минут», без обещаний проверки юристом).
- [ ] **Step 4:** тест — PASS.
- [ ] **Step 5:** коммит `feat(web): home title and subtitle from the owner`.

### Task 2: вопросы о нормах убраны (конструктор, кабинет, примеры)

**Files:**
- Modify: `src/components/constructor/AIPanel.tsx` (только режим «Доработать»; убрать вкладки и код режима `chat`), `src/components/account/AccountShell.tsx` (пункт «ИИ-чат»), `src/app/(account)/account/chat/page.tsx` (→ `redirect("/ai")`), `src/components/ai/PublicChat.tsx` (примеры и подсказка), `src/lib/aiSection.ts` (константа примеров)
- Delete: `src/components/ai/ChatPanel.tsx`, если после правок не используется
- Test: `src/lib/aiSection.test.ts`, `e2e/demo.spec.ts`, `e2e/ai-section.spec.ts`

**Interfaces:** Produces `export const taskExamples: string[]` в `src/lib/aiSection.ts` (3 описания задач, используются в `PublicChat`).

- [ ] **Step 1: тесты.**
  - Vitest `taskExamples describe tasks, not questions about norms`: 3 элемента, ни один не оканчивается «?», ни один не содержит «стать», «норм», «по закону».
  - e2e `demo`: в панели ИИ конструктора нет вкладки «Спросить» (`getByRole("tab", { name: "Спросить" })` — 0), правка через «Доработать» работает как раньше (шаги про «Спросить» удаляются).
  - e2e `ai-section`: `/account/chat` для вошедшего → URL `/ai`; в меню кабинета нет «ИИ-чат»; на вкладке «Подобрать документ» кнопки-примеры — из `taskExamples`.
- [ ] **Step 2:** `npx vitest run src/lib/aiSection.test.ts` и `npx playwright test e2e/demo.spec.ts e2e/ai-section.spec.ts` — FAIL.
- [ ] **Step 3:** реализовать. Подсказка поля ввода в `PublicChat`: «Опишите задачу: какой документ нужен и для чего». Ссылки на `/account/chat` в коде (поиск по проекту) заменить на `/ai`.
- [ ] **Step 4:** тесты из шага 1 — PASS; `npx tsc --noEmit`, `npm run lint`.
- [ ] **Step 5:** коммит `feat(web): questions about norms removed: constructor tab, cabinet chat, examples`.

### Task 3: оговорка у ИИ-проверки

**Files:** Modify `src/app/(site)/check/page.tsx`, страница результата `src/app/(app)/check/[id]/page.tsx` (или её компонент); Test `e2e/check.spec.ts`.

- [ ] **Step 1:** в `check.spec.ts`: на `/check` и на странице результата виден текст оговорки из Global Constraints.
- [ ] **Step 2:** `npx playwright test e2e/check.spec.ts` — FAIL.
- [ ] **Step 3:** добавить оговорку (заметный, но спокойный блок рядом с описанием и над таблицей рисков).
- [ ] **Step 4:** PASS; полный прогон: `make test-web`, `make lint`, `tsc`, e2e дважды после сброса счётчиков.
- [ ] **Step 5:** коммит `feat(web): AI check warns it may miss risks`; отметка в `docs/superpowers/plans/2026-12-03-ali-edits.md` (п. 1, 2, 5, 11, 12 закрыты ответами Алика 04.12).
