import { expect, test } from "./fixtures";

// Client's edits of 02.12: no field blocks the questionnaire; empty ones stay
// blank lines in the document.
test("constructor: steps go on with empty fields", async ({ page }) => {
  await page.goto("/c/trudovoy-dogovor");
  await expect(page.getByText("Шаг 1 из 5")).toBeVisible();
  await page.getByRole("button", { name: "Далее" }).click();
  await expect(page.getByText("Шаг 2 из 5")).toBeVisible();
  await page.getByRole("button", { name: "Далее" }).click();
  await expect(page.getByText("Шаг 3 из 5")).toBeVisible();
  await expect(page.getByText("Обязательное поле")).toHaveCount(0);
});

// «Ваши условия»: the person's terms go to the AI editor as a proposal of edits.
test("constructor: your conditions become AI edit proposals", async ({ page }) => {
  await page.goto("/c/okazanie-uslug");
  const card = page.getByTestId("conditions");
  await card.getByLabel(/Что важно учесть/).fill("Предоплата 30%, остаток в течение 5 дней после подписания акта");
  await card.getByRole("button", { name: "Учесть с ИИ" }).click();
  await expect(page.getByRole("tab", { name: /С ИИ/ })).toHaveAttribute("aria-selected", "true");
  const panel = page.getByRole("complementary", { name: "ИИ-помощник" });
  await expect(panel.getByRole("textbox").first()).toHaveValue(/Учти мои условия.*Предоплата 30%/);
  await expect(panel.getByRole("region", { name: "Предложенные правки" })).toBeVisible({ timeout: 20_000 });
});

// Without the AI (no quota, no provider) the terms still get into the contract.
test("constructor: your conditions go in as a clause without the AI", async ({ page }) => {
  await page.goto("/c/okazanie-uslug");
  const card = page.getByTestId("conditions");
  await card.getByLabel(/Что важно учесть/).fill("предоплата 30%");
  await card.getByRole("button", { name: "Вписать в договор" }).click();
  await expect(page.locator("#blk-user-conditions")).toContainText("Стороны также договорились о следующем: предоплата 30%.");
  // A second time updates the same clause, never adds another.
  await card.getByLabel(/Что важно учесть/).fill("предоплата 50%");
  await card.getByRole("button", { name: "Вписать в договор" }).click();
  await expect(page.locator("#blk-user-conditions")).toContainText("предоплата 50%.");
  await expect(page.locator("#blk-user-conditions")).toHaveCount(1);
  // An added clause can be taken out again (client's edits of 05.12), after
  // a confirmation on the spot; the focus stays in the document.
  const clause = page.locator("#blk-user-conditions");
  await clause.getByRole("button", { name: "Убрать пункт" }).click();
  await expect(clause).toContainText("Убрать пункт?");
  await clause.getByRole("button", { name: "Нет" }).click();
  await expect(clause).toContainText("предоплата 50%.");
  await clause.getByRole("button", { name: "Убрать пункт" }).click();
  await clause.getByRole("button", { name: "Да" }).click();
  await expect(page.locator("#blk-user-conditions")).toHaveCount(0);
  expect(await page.evaluate(() => document.activeElement?.id ?? "")).toMatch(/^blk-/);
  await expect(page.getByRole("article", { name: "Предпросмотр документа" })).not.toContainText("предоплата 50%");
});

// While the AI is answering, «Учесть с ИИ» waits: a second request would wipe
// the first proposals before the person sees them.
test("constructor: «Учесть с ИИ» waits for the answer in progress", async ({ page }) => {
  let first = true;
  await page.route("**/ai/edit", async (route) => {
    if (first) {
      first = false;
      await new Promise((r) => setTimeout(r, 2500));
    }
    await route.continue();
  });
  await page.goto("/c/okazanie-uslug");
  const card = page.getByTestId("conditions");
  const panel = page.getByRole("complementary", { name: "ИИ-помощник" });
  await card.getByLabel(/Что важно учесть/).fill("предоплата 30%");
  await card.getByRole("button", { name: "Учесть с ИИ" }).click();
  await expect(card.getByRole("button", { name: "Учесть с ИИ" })).toBeDisabled();
  await expect(panel.getByRole("region", { name: "Предложенные правки" })).toBeVisible({ timeout: 20_000 });
  await expect(card.getByRole("button", { name: "Учесть с ИИ" })).toBeEnabled();
});

// A power of attorney has no «стороны»: only the AI path is offered.
test("constructor: no «Вписать в договор» for a power of attorney", async ({ page }) => {
  await page.goto("/c/doverennost");
  const card = page.getByTestId("conditions");
  await expect(card.getByRole("button", { name: "Учесть с ИИ" })).toBeVisible();
  await expect(card.getByRole("button", { name: "Вписать в договор" })).toHaveCount(0);
});

// Polish QA 08.12: printing the constructor printed the form; now only the
// document sheet goes to paper, even on a phone with the «Анкета» tab open.
test("constructor: print shows the document sheet only", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 740 });
  await page.goto("/c/zaym");
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  await expect(sheet).toBeHidden(); // the «Анкета» tab is open on a phone
  await page.emulateMedia({ media: "print" });
  await expect(sheet).toBeVisible();
  await expect(page.getByRole("button", { name: "Далее" })).toBeHidden();
  await expect(page.locator("header").first()).toBeHidden();
});
