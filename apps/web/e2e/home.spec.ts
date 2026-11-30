import { expect, signUp, test } from "./fixtures";

test("home: sections in the header and three entries on the first screen", async ({ page }) => {
  await page.goto("/");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(1440);
  const nav = page.getByRole("navigation", { name: "Главное меню" });
  for (const label of ["Главная", "Шаблоны", "ИИ-помощник", "Проверка договоров", "Тарифы", "Калькулятор"]) {
    await expect(nav.getByRole("link", { name: label })).toBeVisible();
  }
  // All three entries fit above the fold on 1440x900.
  for (const id of ["entry-templates", "entry-ai", "entry-check"]) {
    const box = await page.getByTestId(id).boundingBox();
    expect(box && box.y + box.height).toBeLessThanOrEqual(900);
  }
  await expect(page.getByTestId("entry-templates").getByRole("link")).toHaveCount(7); // 6 popular + catalog

  // The live sheet: a field edited in the sheet changes the clause text.
  const sheet = page.getByTestId("live-sheet");
  await sheet.getByLabel("Должность").fill("бухгалтера");
  await expect(sheet.getByLabel("Должность")).toHaveValue("бухгалтера");
  await sheet.getByLabel("Работодатель").fill("ООО «Вектор»");
  await expect(sheet).toContainText("на работу в ООО «Вектор»");
  await sheet.getByRole("combobox").selectOption("0");
  await expect(sheet).toContainText("Испытание при приёме на работу не устанавливается.");
  await sheet.getByRole("combobox").selectOption("2");
  await expect(sheet).toContainText("испытание сроком 2 месяца (ст. 70 ТК РФ)");

  // Templates entry → catalog with the query.
  await page.getByLabel("Какой документ нужен?").fill("аренда");
  await page.getByRole("button", { name: "Найти" }).click();
  await expect(page).toHaveURL(/\/catalog\?q=%D0%B0%D1%80%D0%B5%D0%BD%D0%B4%D0%B0/);

  // Check entry → /check.
  await page.goto("/");
  await page.getByTestId("entry-check").getByRole("link", { name: /Загрузить договор/ }).click();
  await expect(page).toHaveURL(/\/check$/);
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Проверьте договор до подписания");
});

test("home: a question from the first screen is answered in the AI section", async ({ page }) => {
  // A fresh account has its own daily quota (guest quota is shared per IP in e2e runs).
  await page.goto("/register");
  await signUp(page, `e2e-home-${Date.now()}@example.test`, "e2e-home-password");
  await expect(page).toHaveURL(/\/account/);

  let chatRequests = 0;
  page.on("request", (r) => {
    if (r.url().includes("/api/ai/chat")) chatRequests++;
  });
  await page.goto("/");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Какой максимальный испытательный срок?");
  await page.getByRole("button", { name: "Спросить ИИ" }).click();
  await expect(page.getByText("ст. 70 ТК РФ").first()).toBeVisible({ timeout: 20_000 });
  await expect(page.getByText("Какой максимальный испытательный срок?", { exact: true })).toHaveCount(1);
  // The question is dropped from the URL, so a reload does not ask again; a
  // signed-in user gets the saved dialog id instead (?c=), which reopens it.
  await expect(page).toHaveURL(/\/ai(\?c=[0-9a-f-]{36})?$/);
  expect(chatRequests).toBe(1);
  // Going away and back does not resend it either (the Next router state is updated too).
  await page.getByRole("banner").getByRole("link", { name: "Шаблоны" }).click();
  await expect(page).toHaveURL(/\/catalog/);
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Спросите юридического помощника");
  await page.waitForTimeout(1000);
  expect(chatRequests).toBe(1);

  // A repeated ?q= does not break the page.
  await page.goto("/ai?q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA&q=second");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Спросите юридического помощника");
});

test("home: the live sheet fits a phone screen even with long values", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/");
  const sheet = page.getByTestId("live-sheet");
  await sheet.getByLabel("Должность").fill("ведущего специалиста по информационной безопасности");
  await sheet.getByLabel("Работодатель").fill("ООО«ОченьДлинноеНазваниеБезПробеловДляПроверки»");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
