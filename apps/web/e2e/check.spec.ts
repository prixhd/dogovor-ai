import path from "node:path";
import { confirmEmail, expect, signUp, test } from "./fixtures";

const contract = path.resolve(__dirname, "fixtures/contract.docx");

test("contract check: upload, risk table, edits, downloads, history", async ({ page }) => {
  await page.goto("/register");
  const email = `e2e-check-${Date.now()}@example.test`;
  await signUp(page, email, "e2e-check-password");
  await expect(page).toHaveURL(/\/account/);
  await confirmEmail(page, email); // downloads need a confirmed address

  // Wrong files get a clear message: by extension in the browser, by content on the server.
  await page.goto("/check");
  // Client, 04.12: the AI check says plainly that it may miss risks.
  await expect(page.getByText("ИИ может ошибаться и пропустить риски. Для надёжной проверки обратитесь к юристу.")).toBeVisible();
  const file = page.locator("#check-file");
  await file.setInputFiles({ name: "фото.png", mimeType: "image/png", buffer: Buffer.from("\x89PNG\r\n\x1a\n") });
  await expect(page.locator(`p[role="alert"]`)).toContainText("Поддерживаются DOCX, PDF и TXT");
  await file.setInputFiles({ name: "не-договор.docx", mimeType: "application/octet-stream", buffer: Buffer.from("\x89PNG\r\n\x1a\n\x00\x00") });
  await page.getByRole("button", { name: "Проверить договор" }).click();
  await expect(page.locator(`p[role="alert"]`)).toContainText("Поддерживаются DOCX, PDF и TXT");

  // A real contract: the risk table with a verified article.
  await file.setInputFiles(contract);
  await expect(page.getByTestId("check-file-chosen")).toContainText("contract.docx");
  await page.getByRole("button", { name: "Проверить договор" }).click();
  await expect(page).toHaveURL(/\/check\/[0-9a-f-]{36}$/, { timeout: 30_000 });
  const url = page.url();
  await expect(page.getByTestId("check-summary")).toContainText("Найдено рисков");
  await expect(page.getByText("ИИ может ошибаться и пропустить риски. Для надёжной проверки обратитесь к юристу.")).toBeVisible();
  await expect(page.getByText("Проверено ИИ, юристом не проверено")).toBeVisible();
  const table = page.getByRole("table", { name: "Таблица рисков" });
  await expect(table).toContainText("неустойку");
  await expect(table).toContainText("ст. 333 ГК РФ");

  // Edits in the contract: accept the penalty fix; it survives a reload.
  await page.getByRole("tab", { name: "Правки в договоре" }).click();
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  // Find the penalty finding by its text, not by position.
  const penalty = page.getByTestId("check-finding").filter({ hasText: "неустойк" });
  await penalty.getByRole("button", { name: /^Принять правку/ }).click();
  await expect(penalty).toContainText("Принято");
  await expect(sheet).toContainText("не может превышать 10%", { timeout: 30_000 }); // preview re-renders on the server
  await page.reload();
  await page.getByRole("tab", { name: "Правки в договоре" }).click();
  await expect(penalty).toContainText("Принято");
  await expect(sheet).toContainText("не может превышать 10%", { timeout: 30_000 });
  // Undo restores the original paragraph; accept again for the download.
  await penalty.getByRole("button", { name: /^Отменить правку/ }).click();
  await expect(sheet).not.toContainText("не может превышать 10%", { timeout: 30_000 });
  await penalty.getByRole("button", { name: /^Принять правку/ }).click();
  await expect(sheet).toContainText("не может превышать 10%", { timeout: 30_000 });

  // Both files download.
  for (const name of ["Скачать договор с правками", "Скачать таблицу"]) {
    const [dl] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name }).click()]);
    expect(dl.suggestedFilename()).toMatch(/\.docx$/);
  }

  // The check is in the AI history and opens the result.
  await page.goto("/ai?tab=history");
  const item = page.getByRole("list", { name: "История" }).getByRole("link", { name: /Проверка: ДОГОВОР ПОСТАВКИ/ });
  await expect(item).toContainText("Проверка договора");
  await item.click();
  await expect(page).toHaveURL(url);

  // Phone width: no horizontal scroll on the result page.
  await page.setViewportSize({ width: 360, height: 780 });
  await page.reload();
  await expect(page.getByTestId("check-summary")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});
