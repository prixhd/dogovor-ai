import { expect, hydrated, signUp, test, watchCsp } from "./fixtures";

test("CSP: injected markup with an inline handler does not run and is reported", async ({ browser }) => {
  // Its own context, outside the automatic CSP guard: here a violation is the point.
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  // A private page: cached public pages allow inline scripts (accepted risk, docs/decisions.md).
  const res = await page.goto("/login");
  expect(res?.headers()["content-security-policy"]).toContain("'strict-dynamic'");
  // What an XSS hole would let through: markup with an event handler.
  await page.evaluate(() => document.body.insertAdjacentHTML("beforeend", '<img src="/nope.png" onerror="window.__injected = true">'));
  await expect.poll(() => violations.length).toBeGreaterThan(0);
  expect(await page.evaluate(() => (window as unknown as { __injected?: boolean }).__injected)).toBeUndefined();
});

test("CSP: private pages get a nonce, cached public pages the public policy", async ({ request }) => {
  for (const path of ["/c/zaym", "/ai", "/check", "/login", "/register", "/account", "/admin"]) {
    const res = await request.get(path);
    expect(res.headers()["content-security-policy"], path).toMatch(/script-src 'self' 'nonce-[^']+' 'strict-dynamic' 'sha256-/);
  }
  for (const path of ["/", "/catalog", "/tariffs", "/calculator", "/no-such-page"]) {
    const csp = (await request.get(path)).headers()["content-security-policy"];
    expect(csp, path).toMatch(/script-src 'self' 'unsafe-inline'( 'unsafe-eval')?;/);
    expect(csp, path).not.toContain("nonce-");
  }
});

// The 404 page is static and the public pages are cached: their scripts carry
// no nonce and must still run (the page comes alive, the theme switches).
test("CSP: static and cached pages run their scripts without violations", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  await page.goto("/no-such-page");
  await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
  for (const path of ["/tariffs", "/login"]) {
    await page.goto(path);
    await page.getByRole("button", { name: /^(Светлая|Тёмная) тема$/ }).first().click();
    await expect.poll(() => page.evaluate(() => document.documentElement.dataset.theme)).toBe("dark");
    await page.evaluate(() => localStorage.removeItem("theme"));
  }
  expect(violations).toEqual([]);
});

test("sign-out removes questionnaire drafts from the browser", async ({ page }) => {
  const email = `e2e-drafts-${Date.now()}@example.test`;
  await page.goto("/register");
  await signUp(page, email, "e2e-drafts-password");
  await expect(page).toHaveURL(/\/account/);
  await page.evaluate(() => {
    localStorage.setItem("draft:zaym", JSON.stringify({ data: { passport: "4510 135790" } }));
    localStorage.setItem("theme", "dark");
  });
  await page.getByRole("button", { name: "Выйти" }).click();
  await expect.poll(() => page.evaluate(() => localStorage.getItem("draft:zaym"))).toBeNull();
  expect(await page.evaluate(() => localStorage.getItem("theme"))).toBe("dark");
});

// A page's CSP is fixed when the document loads; a client-side navigation only
// fetches data. So a click from a public page (public policy) into a private
// one must load a new document, or the private page would run under the
// public policy. Only a production build shows it (dev renders everything per
// request and does not prefetch): run with `make e2e-prod`.
test("CSP: a link from a public page into a private one loads it under the strict policy", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  await page.goto("/");
  await hydrated(page);
  const docs: string[] = [];
  page.on("response", (r) => { if (r.request().resourceType() === "document") docs.push(new URL(r.url()).pathname); });
  await page.getByRole("link", { name: "Войти" }).first().click();
  await expect(page).toHaveURL(/\/login$/);
  await hydrated(page);
  expect(docs).toContain("/login");
  await page.evaluate(() => document.body.insertAdjacentHTML("beforeend", '<img src="/nope.png" onerror="window.__injected = true">'));
  await expect.poll(() => violations.length).toBeGreaterThan(0);
  expect(await page.evaluate(() => (window as unknown as { __injected?: boolean }).__injected)).toBeUndefined();
});

// The static 404 has no nonce; under a private prefix the strict policy would
// block its scripts. Catch-all routes answer there per request instead.
// (Account and admin render their content on the client after the sign-in
// check, so they answer 200 with the not-found view; both are noindex.)
test("CSP: a missing page under a private prefix runs without violations", async ({ browser }) => {
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  const res = await page.goto("/login/no-such-page");
  expect(res?.status()).toBe(404);
  await hydrated(page);
  await page.goto("/admin/no-such-page");
  await hydrated(page);
  expect(violations).toEqual([]);
});
