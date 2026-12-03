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
});

// Terms sent while the AI is still answering wait for it instead of vanishing.
test("constructor: conditions sent while the AI is busy are not lost", async ({ page }) => {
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
  await expect(panel.getByRole("textbox").first()).toHaveValue(/предоплата 30%/);
  await card.getByLabel(/Что важно учесть/).fill("поставка частями");
  await card.getByRole("button", { name: "Учесть с ИИ" }).click();
  await expect(panel.getByRole("textbox").first()).toHaveValue(/поставка частями/, { timeout: 20_000 });
  await expect(panel.getByRole("region", { name: "Предложенные правки" })).toBeVisible({ timeout: 20_000 });
});
