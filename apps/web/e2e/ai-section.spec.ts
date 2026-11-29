import { expect, test } from "./fixtures";

test("AI section: question, drafting a document, DOCX, history", async ({ page }) => {
  await page.goto("/register");
  await page.getByLabel("Почта").fill(`e2e-ai-${Date.now()}@example.test`);
  await page.getByLabel("Пароль").fill("e2e-ai-password");
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);

  // A question about norms is answered with a verified article.
  await page.goto("/ai");
  const question = "Какой максимальный испытательный срок?";
  await page.getByLabel("Вопрос ИИ-помощнику").fill(question);
  await page.getByRole("button", { name: "Отправить" }).click();
  await expect(page.getByText("ст. 70 ТК РФ").first()).toBeVisible({ timeout: 20_000 });

  // Drafting: the document opens on its own page with the AI mark.
  await page.getByRole("tab", { name: "Составить документ" }).click();
  await page.getByLabel("Опишите документ").fill("договор хранения велосипеда на 3 месяца");
  await page.getByRole("button", { name: "Составить документ" }).click();
  await expect(page).toHaveURL(/\/d\/[0-9a-f-]{36}$/, { timeout: 20_000 });
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  await expect(sheet).toContainText("ХРАНЕНИЯ ВЕЛОСИПЕДА");
  await expect(sheet).toContainText("1.1.");
  await expect(page.getByText("Составлено ИИ, юристом не проверено")).toBeVisible();
  const docUrl = page.url();

  // DOCX download.
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Скачать .docx" }).click()]);
  expect(file.suggestedFilename()).toMatch(/\.docx$/);

  // The cabinet lists it as an AI document and opens it on its page.
  await page.goto("/account");
  await expect(page.getByText("Составлено ИИ").first()).toBeVisible();
  await page.getByRole("link", { name: /хранения велосипеда/ }).first().click();
  await expect(page).toHaveURL(docUrl);

  // History: the dialog and the document; the dialog continues.
  await page.goto("/ai?tab=history");
  const history = page.getByRole("list", { name: "История" });
  await expect(history).toContainText(question);
  await expect(history).toContainText("хранения велосипеда");
  await history.getByRole("button", { name: new RegExp("^" + question.replace("?", "\\?")) }).click();
  await expect(page.getByRole("tab", { name: "Вопрос по нормам" })).toHaveAttribute("aria-selected", "true");
  const chatPanel = page.getByRole("tabpanel", { name: "Вопрос по нормам" });
  await expect(chatPanel.getByText(question, { exact: true })).toBeVisible();
  await page.getByLabel("Вопрос ИИ-помощнику").fill("А для руководителя?");
  await page.getByRole("button", { name: "Отправить" }).click();
  await expect(chatPanel.getByText("А для руководителя?", { exact: true })).toBeVisible();

  // Deleting a dialog removes it from history.
  await page.getByRole("tab", { name: "История" }).click();
  await history.getByRole("button", { name: `Удалить «${question}»` }).click();
  await expect(history).not.toContainText(question);
  await expect(history).toContainText("хранения велосипеда");
});
