import { expect, test } from "@playwright/test";

test("catalog: «Не нашли нужный документ?» leads to the AI draft mode with the search text", async ({ page }) => {
  await page.goto("/catalog");
  const banner = page.getByTestId("draft-banner");
  await expect(banner).toContainText("Не нашли нужный документ?");
  // Visible on the first screen, above the search field.
  const box = await banner.boundingBox();
  const search = await page.getByLabel("Поиск документа").boundingBox();
  expect(box && search && box.y + box.height <= search.y).toBeTruthy();
  expect(box!.y + box!.height).toBeLessThanOrEqual(900);

  // Nothing found: the banner names the query; the button carries it to /ai.
  await page.getByLabel("Поиск документа").fill("аренда самолёта & экипажа");
  await expect(page.getByRole("heading", { name: "Ничего не нашли" })).toBeVisible();
  await expect(banner).toContainText("Не нашли «аренда самолёта & экипажа»?");
  await page.getByTestId("draft-with-ai").click();

  await expect(page.getByTestId("draft-mode")).toBeVisible();
  const input = page.locator("#ai-chat-input");
  await expect(input).toHaveValue(/«аренда самолёта & экипажа»/);
  await expect(input).toBeFocused();
  // Prefill only: nothing was sent, and a reload does not repeat it.
  await expect(page.getByText("Попробуйте спросить:")).toBeVisible();
  await expect(page).toHaveURL(/\/ai$/);
});

test("catalog banner fits the first screen on a phone", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 });
  await page.goto("/catalog");
  const box = await page.getByTestId("draft-banner").boundingBox();
  expect(box!.y + box!.height).toBeLessThanOrEqual(780);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
