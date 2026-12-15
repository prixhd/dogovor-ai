import { expect, openMenu, test } from "./fixtures";

// Client, 04.12: a human lawyer next to the AI. Owner, 05.12: people write to
// the lawyer on the site (help widget), never through Telegram; the lawyer
// sections exist while the API takes help requests.
test("lawyer: sections and the check option follow the help requests setting", async ({ browser, page }) => {
  const cfg = await page.request.get("/api/support/config");
  const lawyerSet = cfg.ok() && (await cfg.json()).enabled === true;
  const sitemap = await (await page.request.get("/sitemap.xml")).text();
  await page.goto("/check");
  const nav = await openMenu(page);
  await expect(page.getByRole("heading", { level: 1 })).toContainText("документ");
  await expect(nav.getByRole("link", { name: "Проверка документов" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Проверка ИИ" })).toBeVisible();

  if (!lawyerSet) {
    expect((await page.request.get("/court")).status()).toBe(404);
    await expect(page.getByRole("heading", { name: "Проверка юристом" })).toHaveCount(0);
    for (const label of ["Судебные документы", "Помощь юриста"]) await expect(nav.getByRole("link", { name: label })).toHaveCount(0);
    expect(sitemap).not.toContain("/lawyer");
    expect(sitemap).not.toContain("/court");
    return;
  }

  await expect(page.getByRole("heading", { name: "Проверка юристом" })).toBeVisible();
  await page.getByRole("main").getByRole("button", { name: "Написать юристу" }).click();
  await expect(page.getByRole("dialog", { name: "Помощь" })).toContainText("Войдите, чтобы написать юристу");
  await page.getByRole("button", { name: "Закрыть помощь" }).click();
  const menu = await openMenu(page);
  for (const label of ["Судебные документы", "Помощь юриста"]) await expect(menu.getByRole("link", { name: label })).toBeVisible();
  await page.keyboard.press("Escape");
  expect(sitemap).toContain("/lawyer");
  expect(sitemap).toContain("/court");

  for (const [path, title] of [["/lawyer", "Помощь юриста"], ["/court", "Судебные документы"]]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
    await expect(page.getByRole("main").getByRole("button", { name: "Написать юристу" })).toBeVisible();
    await expect(page.locator('a[href*="t.me"]')).toHaveCount(0);
    await expect((await openMenu(page)).getByRole("link", { name: title })).toHaveClass(/text-accent-text/);
    await page.keyboard.press("Escape");
  }
  await expect(page.getByTestId("court-icon")).toBeVisible();

  // Check a fresh phone-sized navigation rather than resizing a page
  // with an open menu, retained focus, and client prefetches.
  const baseURL = page.url();
  const phone = await browser.newContext({ viewport: { width: 375, height: 812 } });
  try {
    for (const path of ["/lawyer", "/court", "/check"]) {
      const narrow = await phone.newPage();
      await narrow.goto(new URL(path, baseURL).href, { waitUntil: "domcontentloaded" });
      await expect(narrow.getByRole("main").getByRole("button", { name: "Написать юристу" }).first()).toBeVisible();
      await expect.poll(() => narrow.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
      await narrow.close();
    }
  } finally {
    await phone.close();
  }
});
