import { expect, test } from "./fixtures";

// The main path: a story in the AI chat → a suggested catalog document →
// its constructor → the questionnaire filled from the story.
test("AI suggests a document and fills its questionnaire from the story", async ({ page }) => {
  await page.goto("/ai");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Покупатель не вернул долг за поставку на 250 000 рублей, срок оплаты давно прошёл. Что делать?");
  await page.getByRole("button", { name: "Отправить" }).click();

  const card = page.getByTestId("ai-suggest");
  await expect(card).toContainText("Досудебная претензия о взыскании долга", { timeout: 20_000 });
  await expect(page.getByText("[[DOC")).toHaveCount(0); // the marker is never shown
  // The card says the story will be offered for the questionnaire.
  await expect(card).toContainText("ИИ заполнит анкету по вашим сообщениям");

  await card.getByRole("link", { name: "Составить документ" }).click();
  await expect(page).toHaveURL(/\/c\/pretenziya\?from=ai$/, { timeout: 20_000 });
  const offer = page.getByTestId("ai-prefill");
  await expect(offer).toContainText("250 000 рублей");
  // Until used, the offer survives a reload.
  await page.reload();
  await expect(offer).toContainText("250 000 рублей");

  await offer.getByRole("button", { name: "Заполнить из описания" }).click();
  await expect(offer).toHaveCount(0);
  await expect(page.getByRole("article", { name: "Предпросмотр документа" })).toContainText("250 000 (двести пятьдесят тысяч) рублей");

  // Once used, it is not offered again.
  await page.reload();
  await expect(page.getByTestId("ai-prefill")).toHaveCount(0);
});
