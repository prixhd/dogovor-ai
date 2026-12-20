import { randomUUID } from "node:crypto";
import { expect, signUpApi, test } from "./fixtures";

test("document history pages and searches the whole account", async ({ page }) => {
  await signUpApi(page, `pilot-${randomUUID()}@example.test`, "e2e-pilot-password");
  const token = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  for (let i = 0; i < 26; i++) {
    const response = await page.request.post("/api/documents", {
      data: { templateSlug: "trudovoy-dogovor", title: i === 0 ? "Первая анкета Вектор" : `Анкета Макет ${i}`, draft: true },
      headers: { "X-CSRF-Token": token },
    });
    expect(response.status()).toBe(201);
  }
  await page.goto("/account");
  const pages = page.getByRole("navigation", { name: "Страницы документов" });
  const all = page.getByRole("region", { name: /Все документы/ });
  await expect(pages).toContainText("Страница 1 из 2");
  await expect(all.getByRole("link", { name: "Первая анкета Вектор" })).toHaveCount(0);
  await pages.getByRole("button", { name: "Далее" }).click();
  await expect(all.getByRole("link", { name: "Первая анкета Вектор" })).toBeVisible();
  await expect(pages).toContainText("Страница 2 из 2");
  await pages.getByRole("button", { name: "Назад" }).click();
  await expect(all.getByRole("link", { name: "Первая анкета Вектор" })).toHaveCount(0);
  await page.getByRole("searchbox", { name: "Поиск по документам" }).or(page.getByRole("textbox", { name: "Поиск по документам" })).fill("вектор");
  await expect(all.getByRole("link", { name: "Первая анкета Вектор" })).toBeVisible();
  await expect(pages).toHaveCount(0);
});

test("privacy settings persist across reloads and export only the signed-in profile", async ({ page }) => {
  const email = `privacy-${randomUUID()}@example.test`;
  await signUpApi(page, email, "e2e-privacy-password");
  await page.goto("/account/settings");
  const history = page.getByRole("combobox", { name: /Хранить историю ИИ/ });
  await expect(history).toHaveValue("90");
  await history.selectOption("0");
  await page.getByRole("button", { name: "Сохранить срок" }).click();
  await expect(page.getByText("Настройка сохранена.")).toBeVisible();
  await page.reload();
  await expect(history).toHaveValue("0");
  await expect(page.getByText(/Этот сеанс ·/)).toBeVisible();
  const response = await page.request.get("/api/privacy/export");
  expect(response.ok()).toBe(true);
  expect((await response.json()).account.email).toBe(email);
});

test("clearing questionnaires stops the open editor in another tab", async ({ page }) => {
  await signUpApi(page, `clear-${randomUUID()}@example.test`, "e2e-privacy-password");
  await page.goto("/c/trudovoy-dogovor");
  await page.locator("input[data-field]").first().fill("Учебный черновик");
  await expect(page.getByRole("status").filter({ hasText: "Сохранено в кабинете" })).toBeVisible({ timeout: 15_000 });
  const settings = await page.context().newPage();
  try {
    await settings.goto("/account/settings");
    settings.once("dialog", dialog => dialog.accept());
    await settings.getByRole("button", { name: "Очистить черновики" }).click();
    await expect(settings.getByText(/Очистка выполнена/)).toBeVisible();
    await expect(page.getByRole("heading", { name: "Автосохранение остановлено" })).toBeVisible();
    expect(await page.evaluate(() => Object.keys(localStorage).filter(key => key.startsWith("draft:")))).toEqual([]);
    await page.getByRole("link", { name: "Начать новую анкету" }).click();
    await expect(page.locator("input[data-field]").first()).toBeVisible();
    await expect(page.locator("input[data-field]").first()).not.toHaveValue("Учебный черновик");
  } finally {
    await settings.close();
  }
});
