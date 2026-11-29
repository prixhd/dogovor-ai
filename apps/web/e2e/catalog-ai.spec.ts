import { expect, test } from "@playwright/test";

test("catalog: «Не нашли нужный документ?» leads to the AI draft mode with the search text", async ({ page }) => {
  // Any request to the chat endpoint would mean the prefill was sent.
  let chatRequests = 0;
  page.on("request", (r) => {
    if (r.url().includes("/api/ai/chat")) chatRequests++;
  });

  await page.goto("/catalog");
  const banner = page.getByTestId("draft-banner");
  await expect(banner).toContainText("Не нашли нужный документ?");
  // Visible on the first screen, above the search field.
  const box = await banner.boundingBox();
  const search = await page.getByLabel("Поиск документа").boundingBox();
  expect(box && search && box.y + box.height <= search.y).toBeTruthy();
  expect(box!.y + box!.height).toBeLessThanOrEqual(900);

  // Typing does not move the search field (the banner text is stable).
  await page.getByLabel("Поиск документа").fill("аренда самолёта & экипажа");
  await expect(page.getByRole("heading", { name: "Ничего не нашли" })).toBeVisible();
  expect((await page.getByLabel("Поиск документа").boundingBox())!.y).toBe(search!.y);
  await expect(page.getByText("Шаблона «аренда самолёта & экипажа» пока нет.")).toBeVisible();

  // The search text travels with the button, also when something was found.
  await page.getByLabel("Поиск документа").fill("аренда");
  await expect(page.getByTestId("draft-with-ai")).toHaveAttribute("href", /mode=draft&q=%D0%B0%D1%80%D0%B5%D0%BD%D0%B4%D0%B0$/);
  await page.getByLabel("Поиск документа").fill("аренда самолёта & экипажа");
  const quota = page.getByTestId("ai-quota");
  await page.getByTestId("draft-with-ai").click();

  await expect(page.getByTestId("draft-mode")).toBeVisible();
  const input = page.locator("#ai-chat-input");
  await expect(input).toHaveValue(/«аренда самолёта & экипажа»/);
  await expect(input).toBeFocused();
  await expect(input).toHaveAttribute("aria-describedby", "draft-mode-note");
  await expect(page).toHaveURL(/\/ai$/);
  // Prefill only: no chat request, no error, the quota is untouched.
  await expect(quota).toBeVisible();
  const before = await quota.textContent();
  await page.waitForTimeout(500);
  expect(chatRequests).toBe(0);
  // The chat error is a <p role="alert">; Next's route announcer is an alert too, so scope to <p>.
  await expect(page.locator('p[role="alert"]')).toHaveCount(0);
  await expect(quota).toHaveText(before!);

  // A reload opens the plain section: the prefill is not repeated.
  await page.reload();
  await expect(page.getByTestId("draft-mode")).toHaveCount(0);
  await expect(input).toHaveValue("");
  expect(chatRequests).toBe(0);
});

test("catalog banner and search fit the first screen on a phone", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 });
  await page.goto("/catalog");
  const box = await page.getByTestId("draft-banner").boundingBox();
  expect(box!.y + box!.height).toBeLessThanOrEqual(780);
  const search = await page.getByLabel("Поиск документа").locator("..").boundingBox();
  expect(search!.y).toBeGreaterThanOrEqual(box!.y + box!.height);
  expect(search!.y + search!.height).toBeLessThanOrEqual(780);
  expect(search!.height).toBeGreaterThanOrEqual(44);
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
