import { defineConfig, devices } from "@playwright/test";

/**
 * Demo acceptance scenario (docs/08-mvp-plan.md §1). Reuses `make dev`
 * servers when they are running, otherwise starts them. E2E_BASE_URL points
 * the run at a production build instead (`make e2e-prod`): static and cached
 * pages only behave as in production there.
 */
const crossBrowser = process.env.E2E_CROSS_BROWSER === "1";
const base = process.env.E2E_BASE_URL;
// Dev servers on other ports (e.g. a git worktree while the main checkout's
// `make dev` holds 3000/8080): E2E_DEV_URL=http://localhost:3001
// E2E_API_URL=http://localhost:8081. Start both first; they are reused.
const dev = process.env.E2E_DEV_URL ?? "http://localhost:3000";
const apiHealth = `${process.env.E2E_API_URL ?? "http://localhost:8080"}/healthz`;
export default defineConfig({
  testDir: "e2e",
  globalSetup: "./e2e/global-setup.ts",
  globalTeardown: "./e2e/global-teardown.ts",
  timeout: 90_000,
  expect: { timeout: 10_000 },
  fullyParallel: false,
  // The specs share one `next dev` server that compiles pages on demand; more
  // parallel workers made clicks land before hydration (flaky navigation).
  workers: 3,
  // One retry: a test that passes on the second try is reported as "flaky"
  // in the summary, so a flicker stays visible but no longer turns the
  // whole run red (testing strategy 08.12).
  retries: 1,
  reporter: [["list"]],
  use: { baseURL: base ?? dev, trace: "retain-on-failure", locale: "ru-RU" },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } },
    ...(crossBrowser ? [
      { name: "firefox", use: { ...devices["Desktop Firefox"] } },
      { name: "webkit", use: { ...devices["Desktop Safari"] } },
      { name: "mobile-webkit", use: { ...devices["iPhone 13"] } },
    ] : []),
  ],
  webServer: base ? undefined : [
    { command: "cd ../api && go run ./cmd/api", url: apiHealth, reuseExistingServer: true, timeout: 120_000 },
    { command: "npm run dev", url: dev, reuseExistingServer: true, timeout: 120_000 },
  ],
});
