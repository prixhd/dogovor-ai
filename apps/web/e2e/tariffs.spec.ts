import { expect, test } from "./fixtures";

test("tariffs: three cards, limits from the API, no purchase", async ({ page }) => {
  await page.goto("/tariffs");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Сейчас всё бесплатно");
  for (const id of ["free", "standard", "business"]) await expect(page.getByTestId(`tariff-${id}`)).toBeVisible();

  // The free tariff shows the limits the server actually uses.
  const limits = await (await page.request.get("/api/ai/limits")).json();
  await expect(page.getByTestId("tariff-free")).toContainText(`после входа ${limits.user}`);

  // Paid tariffs are a preview: disabled «Скоро», price to be confirmed.
  for (const id of ["standard", "business"]) {
    const card = page.getByTestId(`tariff-${id}`);
    await expect(card).toContainText("Цена уточняется");
    await expect(card.getByRole("button", { name: "Скоро" })).toBeDisabled();
  }
  await page.getByTestId("tariff-free").getByRole("link", { name: "Начать бесплатно" }).click();
  await expect(page).toHaveURL(/\/register$/);
});

test("tariffs fit a phone screen", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 });
  await page.goto("/tariffs");
  await expect(page.getByTestId("tariff-compare")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
