import { execFileSync } from "node:child_process";
import path from "node:path";
import { enrollMfa, expect, newReadyPage, signUp, test, type Page } from "./fixtures";

// Client, 05.12: «Наш юрист» in the constructor. The window exists only while
// the API takes help requests (SUPPORT_NOTIFY_* on the server).
const slug = "trudovoy-dogovor";

async function lawyerSet(page: Page) {
  const r = await page.request.get("/api/support/config");
  return r.ok() && (await r.json()).enabled === true;
}

function chat(page: Page) {
  return page.getByRole("dialog", { name: "Наш юрист" });
}

test("lawyer chat: a guest is asked to sign in", async ({ page }) => {
  test.skip(!(await lawyerSet(page)), "no lawyer on this server");
  await page.goto(`/c/${slug}`);
  await page.getByRole("button", { name: "Наш юрист" }).click();
  await expect(chat(page)).toContainText("Нужна консультация юриста по документу «Трудовой договор»?");
  await chat(page).getByRole("button", { name: "Да" }).click();
  await expect(chat(page)).toContainText("Войдите, чтобы написать юристу");
  await expect(chat(page).getByRole("link", { name: "Войти" })).toHaveAttribute("href", /\/login\?next=/);
  await chat(page).getByRole("button", { name: "Закрыть окно юриста" }).click();
  await expect(chat(page)).toHaveCount(0);
});

test("lawyer chat: an incomplete document, sending as is, and the thread after a reload", async ({ page }) => {
  test.skip(!(await lawyerSet(page)), "no lawyer on this server");
  await page.goto("/register");
  await signUp(page, `e2e-lawyer-${Date.now()}@example.test`, "e2e-lawyer-password");
  await expect(page).toHaveURL(/\/account/);

  await page.goto(`/c/${slug}`);
  await page.getByRole("button", { name: "Наш юрист" }).click();
  await chat(page).getByRole("button", { name: "Да" }).click();
  const modal = page.getByRole("dialog", { name: "Документ заполнен не полностью" });
  await expect(modal).toBeVisible();
  await modal.getByRole("button", { name: "Заполнить до конца" }).click();
  await expect(chat(page)).toHaveCount(0);
  await expect(page.locator("[data-field]:focus")).toHaveCount(1);

  // Save the document first, so the request is tied to it.
  await page.getByRole("button", { name: "Сохранить" }).first().click();
  await expect(page).toHaveURL(/\?doc=/);

  await page.getByRole("button", { name: "Наш юрист" }).click();
  await chat(page).getByRole("button", { name: "Да" }).click();
  await modal.getByRole("button", { name: "Отправить как есть" }).click();
  await expect(chat(page)).toContainText("Юрист увидит документ со всеми данными, которые вы ввели");
  await chat(page).getByLabel("Что хотите спросить? (необязательно)").fill("Подходит ли договор для удалённой работы?");
  await chat(page).getByRole("button", { name: "Отправить юристу" }).click();
  await expect(chat(page)).toContainText("Отправлено. Юрист ответит здесь и пришлёт письмо на почту.");
  await expect(chat(page).getByTestId("lawyer-thread")).toContainText("Подходит ли договор для удалённой работы?");

  // Back to the saved document: the window opens on the conversation.
  await page.reload();
  await page.getByRole("button", { name: "Наш юрист" }).click();
  await expect(chat(page).getByTestId("lawyer-thread")).toContainText("Подходит ли договор для удалённой работы?");
  await expect(chat(page)).not.toContainText("Нужна консультация");
});

test("lawyer chat: requests in the account, and deleting one", async ({ page }) => {
  test.skip(!(await lawyerSet(page)), "no lawyer on this server");
  await page.goto("/register");
  await signUp(page, `e2e-lawyer-acc-${Date.now()}@example.test`, "e2e-lawyer-password");
  await expect(page).toHaveURL(/\/account/);
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const r = await page.request.post("/api/lawyer/requests", {
    data: { templateSlug: slug, data: {}, edits: {}, message: "Вопрос из кабинета", partial: true },
    headers: { "X-CSRF-Token": csrf },
  });
  expect(r.status()).toBe(201);

  await page.goto("/account");
  await page.getByRole("navigation", { name: "Кабинет" }).getByRole("link", { name: "Обращения", exact: true }).click();
  await expect(page).toHaveURL(/\/account\/lawyer/);
  const item = page.getByRole("button", { name: /Трудовой договор/ });
  await expect(item).toContainText("Ждёт ответа");
  await item.click();
  await expect(page.getByTestId("lawyer-thread")).toContainText("Вопрос из кабинета");

  await page.getByRole("button", { name: "Удалить обращение" }).click();
  const confirm = page.getByRole("dialog", { name: "Удалить обращение?" });
  await expect(confirm).toContainText("Удалить обращение и переписку? Мы их больше не увидим");
  await confirm.getByRole("button", { name: "Удалить" }).click();
  await expect(page.getByText("Обращений пока нет")).toBeVisible();
});

test("lawyer chat: an admin answers and closes a request", async ({ browser, page }) => {
  test.skip(!(await lawyerSet(page)), "no lawyer on this server");
  const stamp = Date.now();
  const userEmail = `e2e-lawyer-u-${stamp}@example.test`;
  await page.goto("/register");
  await signUp(page, userEmail, "e2e-lawyer-password");
  await expect(page).toHaveURL(/\/account/);
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const created = await page.request.post("/api/lawyer/requests", {
    data: { templateSlug: slug, data: { "employer.name": "ООО «Пример»" }, edits: {}, message: "Можно ли без испытательного срока?", partial: true },
    headers: { "X-CSRF-Token": csrf },
  });
  expect(created.status()).toBe(201);

  const admin = await newReadyPage(browser);
  const adminEmail = `e2e-lawyer-a-${stamp}@example.test`;
  await admin.goto("/register");
  await signUp(admin, adminEmail, "e2e-lawyer-password");
  await expect(admin).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", adminEmail, "-role", "admin"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await admin.goto("/admin");
  await enrollMfa(admin);

  await admin.goto("/admin/lawyer");
  await admin.getByRole("button", { name: "Новые" }).click();
  await admin.getByRole("link", { name: /Трудовой договор/ }).first().click();
  await expect(admin.getByRole("article", { name: "Предпросмотр документа" })).toContainText("ООО «Пример»");
  await expect(admin.getByText("Отправлено с незаполненными полями")).toBeVisible();
  await expect(admin.getByTestId("admin-thread")).toContainText("Можно ли без испытательного срока?");
  await admin.getByLabel("Ответ юриста").fill("Можно: испытание необязательно (ст. 70 ТК РФ).");
  await admin.getByRole("button", { name: "Ответить" }).click();
  await expect(admin.getByText("Юрист ответил")).toBeVisible();

  // The user sees the answer in the account.
  await page.goto("/account/lawyer");
  await page.getByRole("button", { name: /Трудовой договор/ }).click();
  await expect(page.getByTestId("lawyer-thread")).toContainText("испытание необязательно");

  await admin.getByRole("button", { name: "Закрыть обращение" }).click();
  await expect(admin.getByText("Закрыто")).toBeVisible();
});

// Owner decision 06.12: the lawyer answers under the «Юрист» role and sees
// only requests to the lawyer (no topic filter, no other admin sections).
test("lawyer chat: the lawyer role answers in the admin area", async ({ browser, page }) => {
  test.skip(!(await lawyerSet(page)), "no lawyer on this server");
  const stamp = Date.now();
  await page.goto("/register");
  await signUp(page, `e2e-lawyer-r-${stamp}@example.test`, "e2e-lawyer-password");
  await expect(page).toHaveURL(/\/account/);
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const created = await page.request.post("/api/lawyer/requests", {
    data: { templateSlug: slug, data: { "employer.name": "ООО «Юрист»" }, edits: {}, message: "Нужен ли испытательный срок?", partial: true },
    headers: { "X-CSRF-Token": csrf },
  });
  expect(created.status()).toBe(201);
  const requestId = ((await created.json()) as { request: { id: string } }).request.id;

  const lawyer = await newReadyPage(browser);
  const lawyerEmail = `e2e-lawyer-l-${stamp}@example.test`;
  await lawyer.goto("/register");
  await signUp(lawyer, lawyerEmail, "e2e-lawyer-password");
  await expect(lawyer).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", lawyerEmail, "-role", "lawyer"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await lawyer.goto("/admin");
  await enrollMfa(lawyer);

  await lawyer.goto("/admin/lawyer");
  await expect(lawyer.getByRole("heading", { name: "Обращения" })).toBeVisible();
  await expect(lawyer.getByRole("group", { name: "Тема" })).toHaveCount(0);
  await expect(lawyer.getByRole("link", { name: "Пользователи" })).toHaveCount(0);
  await expect(lawyer.getByRole("link", { name: /Трудовой договор/ }).first()).toBeVisible();
  // Its own request, not another run's in the shared dev database.
  await lawyer.goto(`/admin/lawyer/${requestId}`);
  await expect(lawyer.getByRole("article", { name: "Предпросмотр документа" })).toContainText("ООО «Юрист»");
  await lawyer.getByLabel("Ответ юриста").fill("Испытание необязательно (ст. 70 ТК РФ).");
  await lawyer.getByRole("button", { name: "Ответить" }).click();
  await expect(lawyer.getByText("Юрист ответил")).toBeVisible();
});

test("help requests: an admin filters site requests and answers a guest", async ({ browser, page }) => {
  test.skip(!(await lawyerSet(page)), "no help requests on this server");
  const stamp = Date.now();
  const guestEmail = `e2e-guest-${stamp}@example.test`;
  await page.goto("/");
  const created = await page.request.post("/api/support/requests", {
    data: { topic: "support", category: "login", message: "Не приходит письмо для входа", email: guestEmail },
    headers: { Origin: new URL(page.url()).origin },
  });
  expect(created.status()).toBe(201);

  const admin = await newReadyPage(browser);
  const adminEmail = `e2e-help-a-${stamp}@example.test`;
  await admin.goto("/register");
  await signUp(admin, adminEmail, "e2e-lawyer-password");
  await expect(admin).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", adminEmail, "-role", "admin"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await admin.goto("/admin");
  await enrollMfa(admin);

  await admin.goto("/admin/lawyer");
  await admin.getByRole("group", { name: "Тема" }).getByRole("button", { name: "Сайт" }).click();
  const item = admin.getByRole("link", { name: /Поддержка: Не могу войти/ }).first();
  await expect(item).toContainText("Не могу войти");
  await item.click();
  await expect(admin.getByText(`Почта для ответа: ${guestEmail}`)).toBeVisible();
  await expect(admin.getByText("Документ не прикреплён")).toBeVisible();
  await admin.getByLabel("Ответ", { exact: true }).fill("Проверьте папку «Спам»");
  await admin.getByRole("button", { name: "Ответить" }).click();
  await expect(admin.getByTestId("admin-thread")).toContainText("Проверьте папку «Спам»");
});
