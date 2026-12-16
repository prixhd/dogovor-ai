import { randomUUID } from "node:crypto";
import { confirmEmail, expect, signUpApi, test } from "./fixtures";

test("saved cards can be used from a later page and deleted from the cabinet", async ({ page }) => {
  await signUpApi(page, `cards-${randomUUID()}@example.test`, "e2e-cards-password");
  const token = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value;
  const oldest = "Карточка Вектор";
  for (let i = 0; i < 26; i++) {
    const response = await page.request.post("/api/parties", {
      data: { kind: "person", title: i === 0 ? oldest : `Карточка Макет ${i}`, data: { name: "Иван Макетов" } },
      headers: { "X-CSRF-Token": token ?? "" },
    });
    expect(response.status()).toBe(201);
  }
  await page.goto("/c/trudovoy-dogovor?mode=cards");
  const picker = page.getByRole("navigation", { name: "Страницы карточек в конструкторе" });
  await picker.getByRole("button", { name: "Далее" }).click();
  await page.getByRole("button", { name: oldest }).click();
  await expect(page.getByText(/Вектор.*заполнено полей/)).toBeVisible();

  await page.goto("/account/cards");
  const cabinetPages = page.getByRole("navigation", { name: "Страницы карточек", exact: true });
  await cabinetPages.getByRole("button", { name: "Далее" }).click();
  await expect(page.getByRole("heading", { name: oldest })).toBeVisible();
  await page.getByRole("button", { name: `Удалить карточку ${oldest}` }).click();
  await page.getByRole("dialog", { name: "Удалить карточку?" }).getByRole("button", { name: "Удалить" }).click();
  await expect(page.getByRole("heading", { name: "Карточка Макет 25" })).toBeVisible();
  await expect(cabinetPages).toHaveCount(0);
});

test("saved AI dialogs can be opened from a later page", async ({ page }) => {
  const email = `dialogs-${randomUUID()}@example.test`;
  await signUpApi(page, email, "e2e-dialogs-password");
  await confirmEmail(page, email);
  const token = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value;
  const oldest = "Как оформить отпуск по трудовому договору?";
  for (const question of [oldest, "Как рассчитать отпуск?"]) {
    const response = await page.request.post("/api/ai/chat", {
      data: { messages: [{ role: "user", content: question }] },
      headers: { "X-CSRF-Token": token ?? "" },
    });
    expect(response.status()).toBe(200);
    expect(await response.text()).toContain("conversationId");
  }
  // Keep the real API and UI while testing two pages without hitting the AI burst limit.
  await page.route(/\/api\/ai\/conversations\?page=/, async (route) => {
    const url = new URL(route.request().url());
    url.searchParams.set("pageSize", "1");
    await route.fulfill({ response: await route.fetch({ url: url.toString() }) });
  });
  await page.goto("/ai?tab=history");
  const pages = page.getByRole("navigation", { name: "Страницы истории ИИ" });
  await pages.getByRole("button", { name: "Далее" }).click();
  await expect(pages).toContainText("Страница 2 из 2");
  await page.getByRole("button", { name: /^Как оформить отпуск/ }).click();
  await expect(page).toHaveURL(/\/ai\?c=[0-9a-f-]{36}$/);
  const chat = page.getByRole("tabpanel", { name: "Подобрать документ" });
  await expect(chat.getByText(oldest, { exact: true })).toBeVisible();
});
