import { expect, finishSignUp, hydrated, newReadyPage, type Page, signUp, test } from "./fixtures";

const email = `e2e-${Date.now()}@example.test`;
const password = "e2e-demo-password";

async function csrf(page: Page) {
  const cookies = await page.context().cookies();
  return cookies.find((c) => c.name === "csrf_token")?.value ?? "";
}

test("demo: landing → constructor A/B/C → login → docx → cabinet", { tag: "@smoke" }, async ({ page, browser }, testInfo) => {
  const accountEmail = email.replace("@", `-${testInfo.project.name}-${testInfo.retry}@`);
  const selectView = async (name: "Анкета" | "Документ") => {
    const tabs = page.getByRole("tablist", { name: "Вид" });
    if (await tabs.isVisible()) await tabs.getByRole("tab", { name, exact: true }).click();
  };
  // 1. Landing with search and sticky topics.
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toContainText("Конструктор юридических документов");
  await expect(page.getByRole("heading", { name: "Как это работает" })).toBeVisible();
  await page.getByTestId("entry-templates").click();

  // 2. Catalog → employment contract.
  await expect(page).toHaveURL(/\/catalog$/);
  await page.getByLabel("Поиск документа").fill("трудовой");
  await page.getByRole("link", { name: /Трудовой договор/ }).first().click();
  await expect(page).toHaveURL(/\/c\/trudovoy-dogovor/);
  // A public → private click loads a new page (strict CSP): wait until it is live.
  await hydrated(page);

  // Mode A: questionnaire updates the live sheet.
  await page.getByLabel("Номер договора").fill("42");
  await page.getByLabel("Дата договора").fill("2026-11-25");
  await selectView("Документ");
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  await expect(sheet).toContainText("ТРУДОВОЙ ДОГОВОР № 42");

  // Guest download asks to log in; the draft survives registration.
  await page.getByRole("button", { name: "Скачать .docx" }).first().click();
  await expect(page.getByRole("dialog", { name: "Войдите, чтобы продолжить" })).toBeVisible();
  await page.getByRole("link", { name: "Создать аккаунт" }).click();
  await page.getByLabel("Имя").fill("Демо");
  await signUp(page, accountEmail, password);
  await finishSignUp(page, accountEmail); // the link confirms the address and signs in
  await expect(page).toHaveURL(/\/c\/trudovoy-dogovor/);
  await selectView("Документ");
  await expect(sheet).toContainText("№ 42");

  // Party cards via API (the card form itself is covered by API tests).
  const token = await csrf(page);
  for (const body of [
    { kind: "org", title: "", data: { name: "ООО «Ромашка»", inn: "7707083893", ogrn: "1027700132195", address: "г. Москва, ул. Вавилова, д. 19", signer_name: "Иванов Иван Иванович", signer_position: "Генеральный директор", signer_basis: "Устава" } },
    { kind: "person", title: "", data: { name: "Петров Пётр Петрович", address: "г. Москва, ул. Ленина, д. 1, кв. 2" } },
  ]) {
    const r = await page.request.post("/api/parties", { data: body, headers: { "X-CSRF-Token": token } });
    expect(r.status()).toBe(201);
  }

  // Mode B: fill both roles from cards.
  await selectView("Анкета");
  await page.getByRole("tablist", { name: "Режим" }).getByRole("tab", { name: /По карточке|Карточки/ }).click();
  await page.getByRole("button", { name: "ООО «Ромашка»" }).click();
  await page.getByRole("button", { name: "Петров Пётр Петрович" }).click();
  await selectView("Документ");
  await expect(sheet).toContainText("ООО «Ромашка», ИНН 7707083893");
  await expect(sheet).toContainText("Петров Пётр Петрович");

  // Remaining required fields.
  await selectView("Анкета");
  await page.getByRole("button", { name: /Работа и срок/ }).click();
  await page.getByLabel("Должность").fill("менеджера по продажам");
  await page.getByLabel("Дата начала работы").fill("2026-12-01");
  await page.getByRole("button", { name: /Оплата и режим/ }).click();
  await page.getByLabel("Оклад в месяц, руб.").fill("80000");
  await selectView("Документ");
  await expect(sheet).toContainText("80 000 (восемьдесят тысяч) рублей");

  // Mode C: AI proposes edits in favour of the employer; accept all.
  await page.getByRole("tablist", { name: "Режим" }).getByRole("tab", { name: /^(С )?ИИ$/ }).click();
  const ai = page.getByRole("complementary", { name: "ИИ-помощник" });
  await ai.getByRole("button", { name: "В пользу: работодатель" }).click();
  await ai.getByRole("button", { name: "Сделай договор в пользу моей стороны" }).click();
  await expect(ai.getByText("Новый пункт").first()).toBeVisible();
  // Each proposal has an explicit way to its clause (no scroll on hover or card click).
  await ai.getByRole("button", { name: "Показать в документе" }).first().click();
  await ai.getByRole("button", { name: /Принять все/ }).click();
  await expect(sheet).toContainText("коммерческую тайну");
  // A clause the person takes out in the document shows as undone in the panel.
  const added = sheet.locator('[id^="blk-"]', { hasText: "коммерческую тайну" }).first();
  await added.getByRole("button", { name: "Убрать пункт" }).click();
  await added.getByRole("button", { name: "Да" }).click();
  await expect(sheet).not.toContainText("коммерческую тайну");
  await expect(ai.getByText("Отменено").first()).toBeVisible();

  // No questions about norms in the constructor (client, 04.12): only edits.
  await expect(ai.getByRole("tab", { name: "Спросить" })).toHaveCount(0);

  // Download DOCX.
  const [download] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Скачать .docx" }).first().click()]);
  expect(download.suggestedFilename()).toMatch(/\.docx$/);
  const path = await download.path();
  const fs = await import("node:fs");
  const bytes = fs.readFileSync(path!);
  expect(bytes.subarray(0, 2).toString()).toBe("PK");
  await expect(page).toHaveURL(/doc=[0-9a-f-]{36}/);
  const docUrl = page.url();
  expect(docUrl).toMatch(/doc=[0-9a-f-]{36}/);
  const docId = new URL(docUrl).searchParams.get("doc")!;

  // Cabinet lists the document and the cards.
  await page.goto("/account");
  await expect(page.getByRole("link", { name: "Трудовой договор" }).first()).toBeVisible();
  await page.goto("/account/cards");
  await expect(page.getByRole("heading", { name: "ООО «Ромашка»" })).toBeVisible();

  // Another account cannot open this document.
  const otherPage = await newReadyPage(browser);
  const other = otherPage.context();
  await otherPage.goto("/register");
  await signUp(otherPage, `other-${accountEmail}`, password);
  await finishSignUp(otherPage, `other-${accountEmail}`);
  await expect(otherPage).toHaveURL(/\/account/);
  const res = await otherPage.request.get(`/api/documents/${docId}`);
  expect(res.status()).toBe(404);
  await other.close();

  // The AI section shows the remaining-questions counter.
  await page.goto("/ai");
  await expect(page.getByTestId("ai-quota")).toContainText(/Осталось \d+ из \d+/);
});
