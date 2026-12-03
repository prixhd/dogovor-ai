# Template cache sync Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans. Steps use checkbox (`- [ ]`) syntax.

**Goal:** every API instance picks up template publish/unpublish/status changes within 30 s.

**Architecture:** `TemplateService.Refresh` reloads the published registry and, on success, clears the parsed-version cache; `Server.RunTemplateRefresh` calls it every 30 s until the context ends; `cmd/api` starts it next to `RunCleanup`.

**Tech Stack:** Go 1.27, pgx, existing `internal/server` test helpers (`newTplService`, `testTemplate`).

**Spec:** `docs/superpowers/specs/2026-12-04-template-sync-design.md`

## Global Constraints
- Go tests only against `TEST_DATABASE_URL` (name contains `test`).
- No personal data in logs.
- Comments in English; docs in Russian.

## Review Focus
- A failed DB read during refresh must keep the old registry and cache (catalog never empties).
- The loop must stop on context cancel (graceful shutdown) and must not run a refresh after it.
- Admin actions still refresh their own instance immediately.

---

### Task 1: Refresh and the loop

**Files:**
- Modify: `apps/api/internal/server/tplservice.go`, `apps/api/internal/server/accounts.go` (next to `RunCleanup`) or a new `apps/api/internal/server/tplrefresh.go`, `apps/api/cmd/api/main.go`
- Test: `apps/api/internal/server/tplservice_test.go`

**Interfaces:**
- Produces: `func (ts *TemplateService) Refresh(ctx context.Context) error`; `func (s *Server) RunTemplateRefresh(ctx context.Context)`; `const templateRefresh = 30 * time.Second`; internal `func (ts *TemplateService) run(ctx context.Context, every time.Duration, log func(error))` used by `RunTemplateRefresh` and tests.

- [ ] **Step 1: failing tests**
  - `TestRefreshSeesChangesFromAnotherInstance`: `ts1, st := newTplService(t)`; `slug := testTemplate(t, ts1, st, "zaym")`; `ts2 := NewTemplateService(st, discardLog)`; `ts2.Reload`; `ts2.Version(ctx, slug, 1)` has status `draft`; via `st`: `SetTemplateVersionStatus(..., store.TplReviewed, ...)` and `UnpublishTemplate(slug)`; `ts2.Refresh(ctx)` → nil; then `ts2.Version(ctx, slug, 1).Status == "reviewed"` and `ts2.Published().Get(slug)` is not found.
  - `TestRefreshKeepsRegistryOnDBError`: service on a store whose pool is closed after the first Reload (own pool from `testutil`); `Refresh` returns an error; `Published().List()` length unchanged.
  - `TestRunRefreshesUntilCancelled`: `go ts2.run(ctx, 10*time.Millisecond, ...)`; unpublish via `st`; poll ≤ 2 s until `Published().Get(slug)` is not found; cancel; `run` returns within 1 s.
- [ ] **Step 2:** `go test ./internal/server -run 'Refresh|RunRefreshes'` → FAIL (undefined `Refresh`/`run`).
- [ ] **Step 3:** implement. `Refresh`: `Reload`; on nil error `ts.versions.Clear()`. `run`: loop `select ctx.Done / time.After(every)`, then `Refresh`, error → `log(err)`. `RunTemplateRefresh`: `s.Templates.run(ctx, templateRefresh, func(err){ s.Log.Error("templates refresh", "err", err) })`. `main.go`: `go srv.RunTemplateRefresh(ctx)`.
- [ ] **Step 4:** same command → PASS; then `make test` and `make lint` → green.
- [ ] **Step 5:** docs: row in `docs/decisions.md`; a line in `docs/04-architecture.md` where the template service is described. Commit `feat(api): refresh template cache every 30 s so every instance sees admin changes`.
