# Public Page Cache Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Serve the public content pages from the Next.js cache (regenerated every 60 s), while the account, constructor, documents, checks, sign-in and admin stay on the per-request nonce CSP.

**Architecture:** Middleware chooses one of two CSPs by path: a strict nonce policy for the private prefixes, and a public policy (`'unsafe-inline'`, no nonce) for everything else. The root layout stops reading `headers()`, so pages are static by default. Private route groups declare themselves dynamic, and the public pages get `revalidate = 60`. API fetches on cached pages fall back to defaults during `next build` and throw at runtime, so a failed regeneration keeps the last good page. CI checks the build output, so a private page can't silently become static.

**Tech Stack:** Next.js 15.5 App Router (ISR, middleware on edge runtime), Vitest, Playwright, Docker Compose, bash.

**Spec:** `docs/superpowers/specs/2026-12-04-public-page-cache-design.md`

## Global Constraints

- Russian UI and docs, English code and comments (CLAUDE.md).
- Cached pages: `revalidate = 60`. API fetches on them use `next: { revalidate: 60 }`, never `cache: "no-store"`.
- Public policy `script-src`: exactly `'self' 'unsafe-inline'`. No nonce and no hash: a hash disables `'unsafe-inline'`.
- Strict policy `script-src`: `'self' 'nonce-…' 'strict-dynamic' 'sha256-<theme>'`, plus `'unsafe-eval'` in dev. The theme hash is computed from `themeScript`, never pasted.
- All other directives are identical in both policies (including `report-uri /api/csp-report`).
- Strict prefixes: `/account`, `/admin`, `/c/`, `/d/`, `/check`, `/ai`, `/login`, `/register`, `/forgot`, `/reset`, `/verify`, `/ui`.
- **Change from the spec:** `/articles` (list) and `/calculator` read `searchParams`, so they stay dynamic but get the public policy. This is recorded in the spec in Task 5.

## Review Focus

1. **API down at deploy time or during regeneration.** Visitors keep the last good page; an empty catalog never replaces it. Test: Task 3, helper throws at runtime.
2. **`next build` without a reachable API** (Docker build). The build succeeds with fallbacks; no crash. Test: Task 3, helper returns fallback in build phase.
3. **A new private page added later without a dynamic declaration.** It would be static, lose its nonce and break. Test: Task 4, CI script fails the build.
4. **404 for an unknown path** (static `/_not-found`). It must get the public policy, otherwise its inline scripts are blocked. Test: Task 2, e2e checks `/no-such-page` has no CSP violations.
5. **Runtime-only settings** (`APP_URL`, `CONTACT_*`, `LEGAL_*`) baked at build time. Canonical URLs and the footer must show production values. Test: Task 4, build args, plus a post-deploy warm-up.

---

### Task 1: Two CSP policies chosen by path

**Files:**
- Create: `apps/web/src/lib/themeScript.ts` (move `themeScript` here from `components/layout/ThemeToggle.tsx`; ThemeToggle imports it)
- Create: `apps/web/src/lib/render-modes.json`: `{ "strictPrefixes": [...Global Constraints list], "cached": ["/", "/catalog", "/tariffs", "/contacts", "/legal/privacy", "/legal/terms", "/articles/[slug]"] }`
- Modify: `apps/web/src/lib/csp.ts`, `apps/web/src/middleware.ts`
- Test: `apps/web/src/lib/csp.test.ts`

**Interfaces:**
- Produces:
  - `isStrictPath(pathname: string): boolean`: true when the path equals a prefix or starts with it; prefixes ending in `/` match only children.
  - `buildCsp(opts: { nonce?: string; themeHash?: string; dev: boolean }): string`: with a nonce, the strict policy; without one, the public policy.
  - `themeHash(): Promise<string>`: returns `sha256-<base64>` of `themeScript` via `crypto.subtle`, memoized at module level.
  - `render-modes.json` shape, used by Task 4.

- [ ] **Step 1: Write failing tests in `csp.test.ts`**
  - `isStrictPath`: true for `/account`, `/account/cards`, `/c/zaym`, `/check`, `/check/abc`, `/login`; false for `/`, `/catalog`, `/tariffs`, `/articles/x`, `/calculator`, `/no-such-page`, `/cards`.
  - The public policy has `script-src` equal to `["'self'", "'unsafe-inline'"]` and no `nonce-` anywhere.
  - The strict policy has `script-src` equal to `["'self'", "'nonce-n'", "'strict-dynamic'", "'sha256-h'"]` for `{nonce:"n", themeHash:"sha256-h", dev:false}`.
  - All other directives are equal between the two policies.
  - `themeHash()` matches `node:crypto` sha256 of `themeScript`.
  - Update the existing tests to the new `buildCsp` signature.
- [ ] **Step 2: Run** `cd apps/web && npx vitest run src/lib/csp.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement** in `csp.ts`. Middleware: when the path is strict, do what it does today and add `themeHash: await themeHash()`; otherwise set the public policy on the response only, with no `x-nonce`. The matcher is unchanged.
- [ ] **Step 4: Run the tests.** Expected: PASS. Run `npx tsc --noEmit`. Expected: clean.
- [ ] **Step 5: Commit** `feat(web): pick strict or public CSP by path`.

### Task 2: Static by default, private pages dynamic

**Files:**
- Modify: `apps/web/src/app/layout.tsx`: remove `headers()` and `nonce`; the theme `<script>` stays, without a nonce attribute.
- Modify: add `export const dynamic = "force-dynamic";` with a one-line comment ("nonce CSP needs per-request rendering") to `src/app/(account)/layout.tsx`, `(admin)/layout.tsx`, `(app)/layout.tsx`, `(auth)/layout.tsx`, `(site)/ai/page.tsx`, `(site)/check/page.tsx`, `(site)/ui/page.tsx`.
- Test: `apps/web/e2e/csp.spec.ts`

**Interfaces:**
- Consumes: the Task 1 policies.

- [ ] **Step 1: Rewrite the CSP e2e tests**
  - The route-header test becomes two loops:
    - strict paths `/c/zaym`, `/ai`, `/check`, `/login`, `/register`, `/account`, `/admin` match `/script-src 'self' 'nonce-[^']+' 'strict-dynamic' 'sha256-/`;
    - public paths `/`, `/catalog`, `/tariffs`, `/calculator`, `/no-such-page` match `/script-src 'self' 'unsafe-inline'(;|$)/` and do not contain `nonce-`.
  - The injection test navigates to `/login` instead of `/` (inline handlers are allowed on public pages: the accepted risk).
  - New test: open `/no-such-page` and `/tariffs`, toggle the theme, and expect zero CSP violations (via `watchCsp`).
- [ ] **Step 2: Run** `npx playwright test e2e/csp.spec.ts --workers=1` against `make dev`. Expected: the public-loop and strict-hash assertions FAIL before Task 1 is wired, or pass if it is. Fix until green.
- [ ] **Step 3: Apply the layout and segment edits.** Run `npx next build` and confirm in the route table that every strict route shows `ƒ`. Then `git checkout apps/web/tsconfig.json` if the build touched it.
- [ ] **Step 4: Run** the full e2e once with `--workers=1`. Expected: all green (the automatic CSP guard in fixtures covers every test).
- [ ] **Step 5: Commit** `feat(web): static root layout, private segments dynamic`.

### Task 3: Cached public pages and safe fetches

**Files:**
- Create: `apps/web/src/lib/buildPhase.ts` (`isBuildPhase()`), `apps/web/src/lib/buildPhase.test.ts`
- Modify:
  - `src/lib/catalog.ts` (`fetchCatalog`);
  - `src/app/(site)/tariffs/page.tsx` (`fetchLimits`);
  - `src/app/(site)/articles/[slug]/page.tsx` (`fetchArticle`, `generateStaticParams`);
  - `src/app/sitemap.ts` (catch around `fetchCatalog`);
  - page configs of `/`, `/catalog`, `/tariffs`, `/contacts`, `/legal/*`, `/articles/[slug]`.
- Test: `src/lib/catalog.test.ts` (new), `src/lib/buildPhase.test.ts`

**Interfaces:**
- Produces:
  - `isBuildPhase(): boolean`: `process.env.NEXT_PHASE === PHASE_PRODUCTION_BUILD` (from `next/constants`).
  - `fetchCatalog(): Promise<TemplateSummary[]>`: same signature; it now throws at runtime on network error or non-2xx and returns `[]` only during the build.

- [ ] **Step 1: Write failing tests** (pattern: `templateFetch.test.ts`, `vi.stubGlobal("fetch")`, `vi.stubEnv("NEXT_PHASE", …)`):
  - `fetchCatalog` returns templates on 200.
  - It throws on 502 and on a fetch `TypeError` when `NEXT_PHASE` is unset.
  - It returns `[]` on a fetch `TypeError` when `NEXT_PHASE="phase-production-build"`.
  - The fetch is called with `next: { revalidate: 60 }` and without `cache: "no-store"`.
- [ ] **Step 2: Run** `npx vitest run src/lib/catalog.test.ts src/lib/buildPhase.test.ts`. Expected: FAIL.
- [ ] **Step 3: Implement**
  - Same build-fallback / runtime-throw rule for `fetchLimits`: in the build, `{limits: defaultLimits, exact: false}`; at runtime it throws instead of falling back.
  - `fetchArticle`: 404 → `null`; other failures throw; in the build, `null` is never reached because `generateStaticParams` returns `[]`.
  - `sitemap.ts` catches `fetchCatalog` errors and lists static pages only.
  - Page configs: replace `force-dynamic` with `export const revalidate = 60;` on the cached list. `/articles/[slug]` adds `export async function generateStaticParams() { return []; }` (on-demand ISR).
  - `/articles` and `/calculator` keep `force-dynamic`.
- [ ] **Step 4: Run** the unit tests. Expected: PASS. Then `npx next build`. Expected: each `cached` route shows `○` with `1m` (or `●` for `/articles/[slug]`), strict routes show `ƒ`.
- [ ] **Step 5: Commit** `feat(web): cache public pages for 60 s, keep last good page on API errors`.

### Task 4: Build guard, build-time settings, deploy warm-up

**Files:**
- Create: `apps/web/scripts/check-render-modes.mjs`
- Modify: `.github/workflows/ci.yml` (run the script right after `npx next build`), `apps/web/package.json` (`"check:render": "node scripts/check-render-modes.mjs"`)
- Modify: `apps/web/Dockerfile` and `infra/docker-compose.prod.yml` `web.build.args`: add `APP_URL`, `CONTACT_EMAIL`, `CONTACT_PHONE`, `CONTACT_TELEGRAM`, `LEGAL_NAME`, `LEGAL_INN`, `LEGAL_OGRN`, `LEGAL_ADDRESS` as `ARG` → `ENV` in the build stage only, from `${VAR:-}`.
- Modify: `infra/deploy.sh`: after a successful `compose up --wait`, warm the cached pages.

**Interfaces:**
- Consumes: `render-modes.json` (Task 1), the build output `.next/prerender-manifest.json` and `.next/app-path-routes-manifest.json`.

- [ ] **Step 1: Write the script with a self-check mode.**
  - It exits 1 and names the route when:
    - a route matching `strictPrefixes` is in `prerender-manifest.routes`;
    - a `cached` static route is missing from it;
    - a `cached` static route has `initialRevalidateSeconds !== 60`.
  - Dynamic-param cached routes are checked in `dynamicRoutes`.
  - It prints `render modes OK: N cached, M strict dynamic` on success.
- [ ] **Step 2: Verify it fails.** Temporarily remove `force-dynamic` from `(account)/layout.tsx`, run `npx next build && npm run check:render`. Expected: exit 1 naming `/account`. Restore the file.
- [ ] **Step 3: Verify it passes** on a clean build. Expected: `render modes OK`.
- [ ] **Step 4: Build args and warm-up.**
  - `deploy.sh`: for each path in `/ /catalog /tariffs /contacts`, `curl -fsS -o /dev/null https://$DOMAIN$path` twice with a 2 s pause, so the first request triggers regeneration with runtime data. A warm-up failure only prints a warning and never rolls back.
  - Check with `bash -n infra/deploy.sh` and `docker compose -f infra/docker-compose.prod.yml config >/dev/null`.
- [ ] **Step 5: Commit** `ci(web): guard render modes; bake public settings at build; warm cache after deploy`.

### Task 5: Measure and document

**Files:**
- Modify:
  - `docs/load-test.md` (new row and summary);
  - `docs/decisions.md` (row: `'unsafe-inline'` on public pages as an accepted risk, `sri` rejected after the spike, Redis/Kubernetes deferred with the return signal);
  - `docs/04-architecture.md` («Защита сайта», «Публичные разделы»: what is cached);
  - `docs/superpowers/specs/2026-12-04-public-page-cache-design.md` (status «утверждено»; `/articles` list and `/calculator` dynamic with the public policy, with the reason).

- [ ] **Step 1: Load test.** Reset the counters, then run `make load-test` (VUS=200, PDF_VUS=5). Then run it again with `VUS=400` to see the new ceiling. Expected: page p95 below the previous 0.15–0.28 s at 200 users and well below 4.7 s at 400; zero errors. If not, record the numbers honestly and stop for a decision.
- [ ] **Step 2: Write the docs** with the measured numbers.
- [ ] **Step 3: Full verification.**
  - `npx vitest run`, `npm run lint`, `npx tsc --noEmit`;
  - the full e2e twice with `--workers=1` after resetting `usage_counters` and `rate_buckets` (via `docker exec dogovor-ai-postgres-1 psql …`);
  - `make test` for the Go API (unchanged, sanity).
- [ ] **Step 4: Commit** `docs: public page cache, load test, decisions`.
- [ ] **Step 5: Independent review** of the branch, then fix its findings. Give the owner the merge commands.
