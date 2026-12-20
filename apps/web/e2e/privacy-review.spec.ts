import path from "node:path";
import { expect, signUpApi, test } from "./fixtures";

// These scenarios exercise explicit human review; the rest of the suite
// automatically confirms to keep its original feature coverage.
test.use({ autoPrivacyReview: false });

const dialogName = "Проверьте данные перед отправкой";

test("privacy: cancelling chat preparation sends no final AI request", async ({ page }) => {
  let finalRequests = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/ai/chat" && request.method() === "POST" && !request.postDataJSON()?.privacyPreview) finalRequests++;
  });
  await page.goto("/ai");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Как оформить договор займа? Курьер Листомир Черновиков.");
  await page.getByRole("button", { name: "Отправить", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: dialogName });
  await expect(dialog).toBeVisible();
  await expect(dialog.getByRole("textbox").first()).toHaveValue(/Листомир Черновиков/);
  expect(finalRequests).toBe(0);
  await dialog.getByRole("button", { name: "Отмена", exact: true }).click();
  await expect(dialog).not.toBeVisible();
  await expect(page.getByRole("alert").filter({ hasText: "Отправка отменена" })).toContainText("Отправка отменена");
  expect(finalRequests).toBe(0);
});

test("privacy: edited prepared chat text is submitted only after confirmation", async ({ page }, testInfo) => {
  await page.goto("/ai");
  await page.getByLabel("Вопрос ИИ-помощнику").fill("Как оформить договор займа? Курьер Листомир Черновиков.");
  await page.getByRole("button", { name: "Отправить", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: dialogName });
  const edited = "Как оформить договор займа на 45789 рублей на 10 месяцев?";
  await dialog.getByRole("textbox").first().fill(edited);
  await page.screenshot({ path: testInfo.outputPath("privacy-review-edited.png"), fullPage: true });
  const sent = page.waitForRequest((request) => new URL(request.url()).pathname === "/api/ai/chat" && request.method() === "POST" && request.postDataJSON()?.privacyReview?.confirmed === true);
  await dialog.getByRole("button", { name: "Отправить подготовленный текст", exact: true }).click();
  const body = (await sent).postDataJSON();
  expect(body.privacyReview.parts[0].text).toBe(edited);
  expect(JSON.stringify(body.privacyReview)).not.toContain("Листомир");
  await expect(page.getByTestId("ai-answer")).toBeVisible({ timeout: 20_000 });
});

test("privacy: uploaded contract can be reviewed and cancelled before analysis", async ({ page }) => {
  await signUpApi(page, `privacy-file-${Date.now()}@example.test`, "e2e-privacy-password");
  let finalRequests = 0;
  page.on("request", (request) => {
    if (new URL(request.url()).pathname === "/api/checks" && request.method() === "POST" && request.postData()?.includes('name="privacyReview"')) finalRequests++;
  });
  await page.goto("/check");
  await page.locator("#check-file").setInputFiles(path.resolve(__dirname, "fixtures/contract.docx"));
  await page.getByRole("button", { name: "Проверить договор", exact: true }).click();
  const dialog = page.getByRole("dialog", { name: dialogName });
  await expect(dialog.getByRole("textbox").first()).toBeVisible();
  expect(await dialog.getByRole("textbox").count()).toBeGreaterThan(1);
  await dialog.getByRole("button", { name: "Отмена", exact: true }).click();
  await expect(page.getByRole("alert").filter({ hasText: "Отправка отменена" })).toContainText("Отправка отменена");
  await expect(page).toHaveURL(/\/check$/);
  expect(finalRequests).toBe(0);
});
