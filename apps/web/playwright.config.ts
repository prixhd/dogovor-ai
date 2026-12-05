import { defineConfig, devices } from "@playwright/test";

/**
 * Demo acceptance scenario (docs/08-mvp-plan.md §1). Reuses `make dev`
 * servers when they are running, otherwise starts them. E2E_BASE_URL points
 * the run at a production build instead (`make e2e-prod`): static and cached
 * pages only behave as in production there.
 */
const base = process.env.E2E_BASE_URL;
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
  reporter: [["list"]],
  use: { baseURL: base ?? "http://localhost:3000", trace: "retain-on-failure", locale: "ru-RU" },
  projects: [{ name: "chromium", use: { ...devices["Desktop Chrome"], viewport: { width: 1440, height: 900 } } }],
  webServer: base ? undefined : [
    { command: "cd ../api && go run ./cmd/api", url: "http://localhost:8080/healthz", reuseExistingServer: true, timeout: 120_000 },
    { command: "npm run dev", url: "http://localhost:3000", reuseExistingServer: true, timeout: 120_000 },
  ],
});
