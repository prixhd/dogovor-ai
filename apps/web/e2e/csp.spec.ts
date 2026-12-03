import { expect, signUp, test, watchCsp } from "./fixtures";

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
