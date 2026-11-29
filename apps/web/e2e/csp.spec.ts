import { expect, test, watchCsp } from "./fixtures";

test("CSP: injected markup with an inline handler does not run and is reported", async ({ browser }) => {
  // Its own context, outside the automatic CSP guard: here a violation is the point.
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  const res = await page.goto("/");
  expect(res?.headers()["content-security-policy"]).toContain("'strict-dynamic'");
  // What an XSS hole would let through: markup with an event handler.
  await page.evaluate(() => document.body.insertAdjacentHTML("beforeend", '<img src="/nope.png" onerror="window.__injected = true">'));
  await expect.poll(() => violations.length).toBeGreaterThan(0);
  expect(await page.evaluate(() => (window as unknown as { __injected?: boolean }).__injected)).toBeUndefined();
});

test("CSP: every HTML route is served with the policy", async ({ request }) => {
  for (const path of ["/", "/catalog", "/c/zaym", "/ai", "/check", "/tariffs", "/calculator", "/articles", "/login", "/register", "/account", "/admin", "/no-such-page"]) {
    const res = await request.get(path);
    expect(res.headers()["content-security-policy"], path).toMatch(/script-src 'self' 'nonce-[^']+' 'strict-dynamic'/);
  }
});

test("sign-out removes questionnaire drafts from the browser", async ({ page }) => {
  const email = `e2e-drafts-${Date.now()}@example.test`;
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel("Пароль").fill("e2e-drafts-password");
  await page.getByRole("checkbox", { name: /Принимаю/ }).check();
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);
  await page.evaluate(() => {
    localStorage.setItem("draft:zaym", JSON.stringify({ data: { passport: "4510 135790" } }));
    localStorage.setItem("theme", "dark");
  });
  await page.getByRole("button", { name: "Выйти" }).click();
  await expect.poll(() => page.evaluate(() => localStorage.getItem("draft:zaym"))).toBeNull();
  expect(await page.evaluate(() => localStorage.getItem("theme"))).toBe("dark");
});
