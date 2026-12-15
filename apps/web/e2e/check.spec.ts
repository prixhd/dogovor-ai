import { randomUUID } from "node:crypto";
import path from "node:path";
import { confirmEmail, expect, signUpApi, test } from "./fixtures";

const contract = path.resolve(__dirname, "fixtures/contract.docx");

test("contract check: upload, risk table, edits, downloads, history", { tag: "@smoke" }, async ({ page }) => {
  const email = `e2e-check-${randomUUID()}@example.test`;
  await signUpApi(page, email, "e2e-check-password");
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
  await page.route("**/api/checks", (route) => route.abort());
  await page.getByRole("button", { name: "Проверить договор" }).click();
  await expect(page.locator("p[role=alert]")).toContainText("Не удалось проверить договор");
  await expect(page.getByTestId("check-file-chosen")).toContainText("contract.docx");
  await page.unroute("**/api/checks");
  await page.getByRole("button", { name: "Проверить договор" }).click();
  await expect(page).toHaveURL(/\/check\/[0-9a-f-]{36}$/, { timeout: 30_000 });
  const url = page.url();
  await expect(page.getByTestId("check-summary")).toContainText("Найдено рисков");
  await expect(page.getByText("ИИ может ошибаться и пропустить риски. Для надёжной проверки обратитесь к юристу.")).toBeVisible();
  await expect(page.getByText("Проверено ИИ, юристом не проверено")).toBeVisible();
  const table = (page.viewportSize()?.width ?? 1440) < 768
    ? page.getByRole("list", { name: "Риски" })
    : page.getByRole("table", { name: "Таблица рисков" });
  await expect(table).toContainText("неустойку");
  await expect(table).toContainText("ст. 333 ГК РФ");

  // Edits in the contract: accept the penalty fix; it survives a reload.
  await page.getByRole("tab", { name: "Правки в договоре" }).click();
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  // Find the penalty finding by its text, not by position.
  const penalty = page.getByTestId("check-finding").filter({ hasText: "неустойк" });
  const savePath = "**/api/documents/*/check";
  let releaseBlockedSave!: () => void;
  const blockedSave = new Promise<void>((resolve) => { releaseBlockedSave = resolve; });
  let firstSaveStarted!: () => void;
  const started = new Promise<void>((resolve) => { firstSaveStarted = resolve; });
  await page.route(savePath, async (route) => {
    firstSaveStarted();
    await blockedSave;
    await route.abort().catch(() => undefined);
  }, { times: 1 });
  await penalty.getByRole("button", { name: /^Принять правку/ }).click();
  await started;
  await expect(penalty).toContainText("Принято");
  const saved = page.waitForResponse((response) =>
    response.request().method() === "PATCH" && response.url().endsWith("/check"),
  );
  // Reload while the first save has never reached the server.
  const reloading = page.reload();
  releaseBlockedSave();
  await reloading;
  expect((await saved).ok()).toBe(true);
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
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);

  // The pending local undo must not overwrite a newer revision.
  await page.getByRole("tab", { name: "Правки в договоре" }).click();
  const rejectedSave = page.waitForRequest((request) =>
    request.method() === "PATCH" && request.url().endsWith("/check"),
  );
  await page.route(savePath, (route) => route.abort(), { times: 1 });
  await penalty.getByRole("button", { name: /^Отменить правку/ }).click();
  await rejectedSave;
  const endpoint = `/api/documents/${new URL(url).pathname.split("/").pop()}`;
  const token = (await page.context().cookies()).find((cookie) => cookie.name === "csrf_token")?.value ?? "";
  const updated = await page.request.patch(endpoint, {
    data: { title: "Новая версия из другой вкладки" },
    headers: { "X-CSRF-Token": token },
  });
  expect(updated.ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("button", { name: "Сохранить отдельную копию" })).toBeVisible();
  const original = (await (await page.request.get(endpoint)).json()).document;
  expect(original.updatedAt).toBe((await updated.json()).document.updatedAt);
  expect(Object.values(original.checkDecisions)).toContain("accepted");
  await page.getByRole("tab", { name: "Правки в договоре" }).click();
  await expect(penalty.getByRole("button", { name: /^Принять правку/ })).toBeVisible();
});
