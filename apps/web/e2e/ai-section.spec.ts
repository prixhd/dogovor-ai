import { confirmEmail, expect, signUp, test } from "./fixtures";
import { taskExamples } from "../src/lib/aiSection";

test("AI section: question, drafting a document, DOCX, history", async ({ page }) => {
  await page.goto("/register");
  const email = `e2e-ai-${Date.now()}@example.test`;
  await signUp(page, email, "e2e-ai-password");
  await expect(page).toHaveURL(/\/account/);
  await confirmEmail(page, email); // downloads need a confirmed address

  // A task gets a suggested catalog document with verified articles.
  await page.goto("/ai");
  const question = taskExamples[0];
  await page.getByLabel("Вопрос ИИ-помощнику").fill(question);
  await page.getByRole("button", { name: "Отправить" }).click();
  await expect(page.getByTestId("ai-suggest")).toContainText("Договор найма квартиры", { timeout: 20_000 });
  await expect(page.getByText("ст. 606 ГК РФ").first()).toBeVisible();
  // The dialog is saved: «Новый диалог» appears and the URL points at it.
  await expect(page.getByRole("button", { name: "Новый диалог" })).toBeVisible();
  await expect(page).toHaveURL(/\/ai\?c=[0-9a-f-]{36}$/);

  // Drafting: the document opens on its own page with the AI mark.
  await page.getByRole("tab", { name: "Составить документ" }).click();
  await page.getByLabel("Опишите документ").fill("договор хранения велосипеда на 3 месяца");
  await page.getByRole("button", { name: "Составить документ" }).click();
  await expect(page).toHaveURL(/\/d\/[0-9a-f-]{36}$/, { timeout: 20_000 });
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  await expect(sheet).toContainText("ХРАНЕНИЯ ВЕЛОСИПЕДА");
  await expect(sheet).toContainText("1.1.");
  await expect(page.getByText("Составлено ИИ, юристом не проверено")).toBeVisible();
  // Every cited article is checked against the norms base.
  await expect(page.getByLabel("Ссылки на нормы в документе")).toContainText("ГК РФ");
  const docUrl = page.url();

  // DOCX download.
  const [file] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Скачать .docx" }).click()]);
  expect(file.suggestedFilename()).toMatch(/\.docx$/);

  // The cabinet lists it as an AI document and opens it on its page.
  await page.goto("/account");
  const row = page.getByRole("row", { name: /хранения велосипеда/ });
  await expect(row).toContainText("Составлено ИИ");
  await row.getByRole("link", { name: /хранения велосипеда/ }).click();
  await expect(page).toHaveURL(docUrl);

  // History: the dialog and the document; the dialog continues.
  await page.goto("/ai?tab=history");
  const history = page.getByRole("list", { name: "История" });
  await expect(history).toContainText(question);
  await expect(history).toContainText("хранения велосипеда");
  await history.getByRole("button", { name: new RegExp("^" + question.replace("?", "\\?")) }).click();
  await expect(page.getByRole("tab", { name: "Подобрать документ" })).toHaveAttribute("aria-selected", "true");
  const chatPanel = page.getByRole("tabpanel", { name: "Подобрать документ" });
  await expect(chatPanel.getByText(question, { exact: true })).toBeVisible();
  await page.getByLabel("Вопрос ИИ-помощнику").fill("А для руководителя?");
  await page.getByRole("button", { name: "Отправить" }).click();
  await expect(chatPanel.getByText("А для руководителя?", { exact: true })).toBeVisible();
  // Wait for the answer, so the turn is saved in the same conversation.
  await expect(chatPanel.getByTestId("ai-answer").filter({ hasText: /^Коротко:/ })).toHaveCount(2, { timeout: 20_000 });
  await expect(chatPanel.getByRole("textbox")).toBeEnabled();

  // Deleting a dialog removes it from history.
  await page.getByRole("tab", { name: "История" }).click();
  await history.getByRole("button", { name: `Удалить «${question}»` }).click();
  await expect(history).not.toContainText(question);
  await expect(history).toContainText("хранения велосипеда");
});

// Client's answer of 04.12: the norms chat is gone from the cabinet (its old
// address leads to the AI section) and the examples describe tasks.
test("AI section: no norms chat in the cabinet, task examples", async ({ page }) => {
  await page.goto("/register");
  await signUp(page, `e2e-ai-nochat-${Date.now()}@example.test`, "e2e-ai-password");
  await expect(page).toHaveURL(/\/account/);
  await expect(page.getByRole("link", { name: "ИИ-чат" })).toHaveCount(0);
  await page.goto("/account/chat");
  await expect(page).toHaveURL(/\/ai$/);
  for (const e of taskExamples) {
    await expect(page.getByRole("button", { name: e })).toBeVisible();
  }
});

// Client, 04.12 (п. 13): the duty in the chat comes from the calculator, with
// a card and a link that opens the calculator with the same values.
test("AI chat: the state duty from the calculator, with a card", async ({ page }) => {
  await page.goto("/ai");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Какая госпошлина за иск на 500 000 рублей?");
  await page.getByRole("button", { name: "Отправить" }).click();
  const card = page.getByTestId("ai-duty");
  await expect(card).toBeVisible({ timeout: 20_000 });
  await expect(card).toContainText("Госпошлина");
  await expect(card).toContainText("Суд общей юрисдикции");
  await expect(card).toContainText("15 000 ₽");
  await expect(card).toContainText("Арбитражный суд");
  await expect(card).toContainText("30 000 ₽");
  await expect(card).toContainText("ст. 333.19 НК РФ");
  await card.getByRole("link", { name: "Открыть калькулятор" }).click();
  await expect(page).toHaveURL(/\/calculator\?tab=duty&amount=500000/);
  await expect(page.getByRole("tab", { name: "Госпошлина" })).toHaveAttribute("aria-selected", "true");
  await expect(page.getByLabel("Цена иска, ₽")).toHaveValue("500 000");
});


// The duty card is not stored: a saved chat shows it again after a reload.
test("AI chat: the duty card stays after a reload", async ({ page }) => {
  await page.goto("/register");
  await signUp(page, `e2e-duty-${Date.now()}@example.test`, "e2e-duty-password");
  await expect(page).toHaveURL(/\/account/);
  await page.goto("/ai");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Какая госпошлина за иск на 500 000 рублей?");
  await page.getByRole("button", { name: "Отправить" }).click();
  await expect(page.getByTestId("ai-duty")).toBeVisible({ timeout: 20_000 });
  await expect(page).toHaveURL(/\/ai\?c=[0-9a-f-]{36}$/);
  await page.reload();
  const card = page.getByTestId("ai-duty");
  await expect(card).toBeVisible({ timeout: 20_000 });
  await expect(card).toContainText("15 000 ₽");
  await expect(card).toContainText("30 000 ₽");
  await expect(page.getByTestId("ai-duty")).toHaveCount(1);
});
