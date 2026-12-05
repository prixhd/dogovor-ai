import { expect, openMenu, test } from "./fixtures";

// Client, 04.12: a human lawyer next to the AI. The lawyer's link comes from
// the server's environment (LAWYER_TELEGRAM); without it there are no lawyer
// sections at all. The server decides, so the test asks it, not process.env.
test("lawyer: sections and the check option follow the lawyer's link", async ({ page }) => {
  const lawyerSet = (await page.request.get("/lawyer")).status() === 200;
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

  const write = /^https:\/\/t\.me\/[A-Za-z0-9_]{4,32}$/;
  await expect(page.getByRole("heading", { name: "Проверка юристом" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Написать юристу в Telegram" })).toHaveAttribute("href", write);
  for (const label of ["Судебные документы", "Помощь юриста"]) await expect(nav.getByRole("link", { name: label })).toBeVisible();
  expect(sitemap).toContain("/lawyer");
  expect(sitemap).toContain("/court");

  for (const [path, title] of [["/lawyer", "Помощь юриста"], ["/court", "Судебные документы"]]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(title);
    const button = page.getByRole("main").getByRole("link", { name: "Написать юристу в Telegram" });
    await expect(button).toHaveAttribute("href", write);
    await expect(button).toHaveAttribute("target", "_blank");
    await expect(button).toHaveAttribute("rel", /noopener/);
    await expect((await openMenu(page)).getByRole("link", { name: title })).toHaveClass(/text-accent-text/);
    await page.keyboard.press("Escape");
  }
  await expect(page.getByTestId("court-icon")).toBeVisible();

  // Phone width: no horizontal scroll on the lawyer's pages and the check.
  await page.setViewportSize({ width: 375, height: 812 });
  for (const path of ["/lawyer", "/court", "/check"]) {
    await page.goto(path);
    await expect(page.getByRole("link", { name: "Написать юристу в Telegram" }).first()).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(375);
  }

  // The lawyer is also among the contacts (when the site has them); no names, only the role.
  if ((await page.request.get("/contacts")).status() === 200) {
    await page.goto("/contacts");
    await expect(page.getByRole("main").getByText("Юрист", { exact: true })).toBeVisible();
  }
});
