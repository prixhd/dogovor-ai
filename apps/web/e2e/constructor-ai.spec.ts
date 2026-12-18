import { expect, test } from "./fixtures";

// An article that is not in the norms base is marked «не подтверждено» under
// the AI's edits (the server's answer is replaced here: the demo provider
// cites only articles that are in the base).
test("constructor AI: an article outside the norms base is marked unverified", async ({ page }) => {
  await page.route("**/api/ai/edit", async (route) => {
    if (route.request().postDataJSON()?.privacyPreview) { await route.fallback(); return; }
    return route.fulfill({
      json: {
        summary: "Правок не нужно.",
        ops: [],
        citations: [
          { ref: "ст. 57 ТК РФ", verified: true, title: "Содержание трудового договора" },
          { ref: "ст. 9999 ГК РФ", verified: false },
        ],
        remaining: 10,
        limit: 30,
      },
    });
  });
  await page.goto("/c/trudovoy-dogovor");
  await page.getByRole("tab", { name: "С ИИ" }).click();
  const ai = page.getByRole("complementary", { name: "ИИ-помощник" });
  await ai.getByLabel("Что изменить?").fill("Проверь договор");
  await ai.getByRole("button", { name: "Предложить правки" }).click();
  await expect(ai.getByText("ст. 9999 ГК РФ, не подтверждено")).toBeVisible();
  await expect(ai.getByText("Наличие статьи в базе не подтверждает правильность вывода ИИ или применимость нормы к вашей ситуации.", { exact: true })).toBeVisible();
  await expect(ai.getByText("ст. 57 ТК РФ, есть в базе", { exact: true })).toBeVisible();
});
