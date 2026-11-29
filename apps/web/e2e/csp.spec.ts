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
