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
  await card.getByRole("button", { name: "Учесть в договоре" }).click();
  await expect(page.getByRole("tab", { name: /С ИИ/ })).toHaveAttribute("aria-selected", "true");
  const panel = page.getByRole("complementary", { name: "ИИ-помощник" });
  await expect(panel.getByRole("textbox").first()).toHaveValue(/Учти мои условия.*Предоплата 30%/);
  await expect(panel.getByRole("region", { name: "Предложенные правки" })).toBeVisible({ timeout: 20_000 });
});
