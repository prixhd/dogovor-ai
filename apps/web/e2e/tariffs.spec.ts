import { expect, signUpApi, test } from "./fixtures";

test("tariffs: three cards, limits from the API, no purchase", async ({ page }) => {
  await page.goto("/tariffs");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Сейчас всё бесплатно");
  for (const id of ["free", "standard", "business"]) await expect(page.getByTestId(`tariff-${id}`)).toBeVisible();

  // The free tariff shows the limits the server actually uses, for guests and users.
  const limits = await (await page.request.get("/api/ai/limits")).json();
  const free = page.getByTestId("tariff-free");
  await expect(free).toContainText(`гостю ${limits.guest} `);
  await expect(free).toContainText(`после входа ${limits.unverified ?? limits.user} `);
  if (limits.unverified < limits.user) await expect(free).toContainText(`с подтверждённой почтой ${limits.user} `);
  await expect(free).toContainText("После входа: скачивание DOCX");

  // Paid tariffs are a preview: disabled «Скоро», price to be confirmed.
  for (const id of ["standard", "business"]) {
    const card = page.getByTestId(`tariff-${id}`);
    await expect(card).toContainText("Цена уточняется");
    await expect(card.getByRole("button", { name: "Скоро" })).toBeDisabled();
  }
  await free.getByRole("link", { name: "Начать бесплатно" }).click();
  await expect(page).toHaveURL(/\/register$/);
});

test("tariffs: a signed-in user is offered to create a document", async ({ page }) => {
  await signUpApi(page, `e2e-tariffs-${Date.now()}@example.test`, "e2e-tariffs-password");
  await page.goto("/tariffs");
  const free = page.getByTestId("tariff-free");
  await expect(free.getByRole("link", { name: "Создать документ" })).toHaveAttribute("href", "/catalog");
  await expect(free.getByRole("link", { name: "Начать бесплатно" })).toHaveCount(0);
});

test("tariffs fit a phone screen; the table scrolls inside its block", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 });
  await page.goto("/tariffs");
  const table = page.getByTestId("tariff-compare");
  await expect(table).toBeVisible();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
  await expect.poll(() => table.evaluate((el) => el.scrollWidth > el.clientWidth)).toBe(true);
});
