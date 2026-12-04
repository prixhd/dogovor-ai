# Правки Алика, этап 2: разделы юриста и шапка — план

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** разделы «Проверка документов» (ИИ и юрист), «Помощь юриста», «Судебные документы», шапка с «Ещё», контакты и юрист из окружения.

**Architecture:** данные юриста — переменная `LAWYER_TELEGRAM`, как `CONTACT_*`; логика меню и разбора — в `src/lib` (Vitest), страницы и шапка — e2e. Сервер (Go) не меняется.

**Tech Stack:** Next.js 15, TypeScript, Tailwind, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-04-ali-edits-3-sections-design.md`

## Global Constraints
- Пункты шапки ровно: «Составить документ», «Проверка документов», «Судебные документы», «Помощь юриста», «ИИ-помощник», «Калькулятор», «Тарифы»; в «Ещё» — «Статьи», «Контакты».
- Кнопка юриста: «Написать юристу в Telegram», ссылка `https://t.me/<name>`, `target="_blank" rel="noopener noreferrer"`.
- Без юриста в окружении: `/lawyer`, `/court` — 404, нет в шапке и `sitemap.xml`, нет карточки на `/check`.
- Имя юриста не показываем. Цен нет. Никаких контактов в коде.

## Review Focus
1. Шапка 1280 px с юристом, статьями, контактами и вошедшим пользователем — без горизонтальной прокрутки (тест в Task 2).
2. «Ещё» закрывается по Escape, клику мимо и переходу на страницу (тест в Task 2).
3. Активный пункт подсвечивается и внутри «Ещё» (`/articles/x` → кнопка «Ещё» подсвечена).
4. Кэшируемые `/lawyer`, `/court` попадают в `render-modes.json` и прогрев `infra/deploy.sh` — иначе первый посетитель ждёт сборки.
5. `LAWYER_TELEGRAM` с мусором (`https://evil.example/x`, пробелы) не даёт ссылку (тест в Task 1).

---

### Task 1: юрист в `siteInfo`, меню в `sections`
**Files:** `src/lib/siteInfo.ts`, `src/lib/sections.ts`; тесты `src/lib/siteInfo.test.ts`, `src/lib/sections.test.ts`.
**Interfaces (Produces):** `telegramName(raw: string): string | null`; `lawyerFrom(env): Contact | null` (label «Юрист»); `siteLawyer()`; `headerNav({ articles, contacts, lawyer }): { main: Section[]; more: Section[] }`; `siteSections` с полем `lawyer?: true` у `/court`, `/lawyer`.
- [ ] Тесты: `lawyerFrom` для `@name`, `t.me/name`, `https://t.me/name` → `https://t.me/name`; пусто, `https://evil.example/x`, `ab` → null. `contactsFrom` с `LAWYER_TELEGRAM` — последняя строка «Юрист». `headerNav` без юриста — нет `/court`, `/lawyer`; с юристом — порядок из Global Constraints; `more` = статьи, контакты по флагам.
- [ ] FAIL → реализация → PASS; коммит `feat(web): lawyer link from the environment; header sections with «Ещё»` (вместе с Task 2).

### Task 2: шапка с «Ещё», окружение
**Files:** `src/components/layout/Header.tsx`, `src/app/(site)/layout.tsx`, `src/app/(app)/layout.tsx`, `src/app/sitemap.ts`, `.env.example`, `apps/web/Dockerfile`, `infra/docker-compose.prod.yml`, `infra/deploy.sh`, `src/lib/render-modes.json`, `docs/runbook.md`; тест `e2e/home.spec.ts`.
- [ ] e2e: «header: the full menu fits 1280px» — с пунктами юриста (добавляет недостающие так же, как сейчас «Контакты»); «header: «Ещё» opens and closes» — клик открывает список со «Статьи», Escape и клик мимо закрывают. Тест «contacts stay hidden until set» определяет состояние по ответу `/contacts`, а не по `process.env`.
- [ ] FAIL → реализация → PASS → коммит.

### Task 3: страницы юриста, «Проверка документов», контакты
**Files:** создать `src/app/(site)/lawyer/page.tsx`, `src/app/(site)/court/page.tsx`, `src/components/lawyer/LawyerButton.tsx`, `src/components/lawyer/CourtIcon.tsx`; изменить `src/app/(site)/check/page.tsx`; тест `e2e/lawyer.spec.ts`, `e2e/check.spec.ts`.
- [ ] e2e `lawyer.spec.ts`: если `/lawyer` отвечает 200 — h1 «Помощь юриста», кнопка ведёт на `https://t.me/`, `/court` — h1 «Судебные документы» и та же кнопка, на `/check` есть «Проверка юристом», в шапке есть оба пункта, в `sitemap.xml` оба адреса; если 404 — `/court` тоже 404, на `/check` нет «Проверка юристом», в шапке и карте сайта их нет. `check.spec`: h1 содержит «документ», в шапке «Проверка документов».
- [ ] FAIL → реализация → PASS; полный прогон (unit, lint, tsc, e2e дважды); `docs/decisions.md`, `docs/data-privacy.md`, `STATUS.md`; коммит `feat(web): lawyer help, court documents, document check by AI or lawyer`.
