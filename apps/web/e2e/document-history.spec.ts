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
