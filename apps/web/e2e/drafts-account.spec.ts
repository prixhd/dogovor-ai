import { expect, signUpApi, test } from "./fixtures";

// Owner decision 09.12: signing out clears the browser copy of a draft (a
// shared computer must not keep passport data), so a signed-in user's
// questionnaire is saved to the account and is there after signing in again.
test("constructor: a signed-in draft survives signing out and in", async ({ page }) => {
  const email = `e2e-draft-${Date.now()}@example.test`;
  const password = "e2e-draft-password";
  await signUpApi(page, email, password);

  await page.goto("/c/trudovoy-dogovor");
  await page.locator("input[data-field]").first().fill("ООО «Черновик»");
  await expect(page.getByRole("status").filter({ hasText: "Сохранено в кабинете" })).toBeVisible({ timeout: 15_000 });

  await page.goto("/account");
  await Promise.all([page.waitForResponse((r) => r.url().endsWith("/api/auth/logout")), page.getByRole("button", { name: "Выйти" }).click()]);
  expect(await page.evaluate(() => Object.keys(localStorage).filter((k) => k.startsWith("draft:")))).toEqual([]);

  const login = await page.request.post("/api/auth/login", { data: { email, password } });
  expect(login.ok()).toBe(true);
  // Opening the template afresh (no browser copy, no ?doc=) offers to continue the draft.
  await page.goto("/c/trudovoy-dogovor");
  const banner = page.getByRole("status").filter({ hasText: "У вас есть черновик" });
  await expect(banner).toBeVisible();
  await banner.getByRole("button", { name: "Продолжить" }).click();
  await expect(page).toHaveURL(/\?doc=/);
  await expect(page.locator("input[data-field]").first()).toHaveValue("ООО «Черновик»");

  await page.goto("/account");
  const row = page.getByRole("row", { name: /Трудовой договор/ }).first();
  await expect(row.getByText("Черновик")).toBeVisible();
  await expect(page.getByText("Черновики без изменений удаляются через 30 дней.")).toBeVisible();
  await row.getByRole("link").first().click();
  await expect(page.locator("input[data-field]").first()).toHaveValue("ООО «Черновик»");
});
