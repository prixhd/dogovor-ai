# apps/web — сайт договор.ai

Next.js 15 (App Router), TypeScript, Tailwind 4. Запускается из корня проекта: `make dev` (Postgres, API и сайт вместе). Браузер ходит в API через rewrites (`/api/*` → Go на `:8080`), поэтому cookie сессии first-party.

## Где что
- `src/app/` — страницы по группам маршрутов: `(site)` — публичные разделы, `(app)` — конструктор, документ ИИ, проверка договоров, `(auth)` — вход и регистрация, `(account)` — кабинет, `(admin)` — админка.
- `src/components/` — компоненты по разделам; `src/lib/` — клиент API, CSP, проверки полей, общая логика.
- `src/middleware.ts`, `src/lib/csp.ts`, `src/lib/render-modes.json` — CSP и список закрытых разделов (`docs/04-architecture.md` → «Защита сайта»).
- `e2e/` — сценарии Playwright; `scripts/check-render-modes.mjs` — проверка режимов рендера после сборки.

## Команды (из `apps/web`)
- `npm run dev` — только сайт (обычно запускается через `make dev`).
- `npm test` — Vitest; `npm run lint` — ESLint; `npx tsc --noEmit` — типы.
- `npm run build` и `npm run check:render` — продакшн-сборка и проверка, что закрытые страницы динамические.
- `npm run test:e2e` — Playwright против запущенного `make dev` (из корня: `make e2e`).

Общая документация — `README.md` в корне и `docs/`.
