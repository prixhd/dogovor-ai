import { expect, finishSignUp, signUp, test, type Page } from "./fixtures";

// QA negatives that need a real browser: native <dialog> and Escape, real
// paste into a length-limited field, maxLength, double clicks against a real
// server. The full matrix is in docs/qa-test-matrix.md.

/** Counts requests to an API path while `fn` runs. */
async function countRequests(page: Page, method: string, path: string, fn: () => Promise<void>) {
  let n = 0;
  const on = (r: { method(): string; url(): string }) => {
    if (r.method() === method && new URL(r.url()).pathname === path) n++;
  };
  page.on("request", on);
  await fn();
  page.off("request", on);
  return n;
}

test("sign-up: password 7 and 129 characters refused under the field, 8 Cyrillic accepted", async ({ page }) => {
  await page.goto("/register");
  const email = `e2e-qa-${Date.now()}@example.test`;
  const password = page.getByLabel(/^Пароль/);
  const sent = await countRequests(page, "POST", "/api/auth/register", async () => {
    await signUp(page, email, "ж".repeat(7));
    await expect(password).toHaveAttribute("aria-invalid", "true");
  });
  expect(sent).toBe(0); // refused in the browser, before the request
  await expect(page.getByText("Пароль должен быть не короче 8 символов")).toBeVisible();
  await expect(page).toHaveURL(/\/register/);
  await signUp(page, email, "a".repeat(129));
  await expect(page.getByText("Пароль слишком длинный")).toBeVisible();
  // The eye button shows the text and hides it again.
  await page.getByRole("button", { name: "Показать пароль" }).click();
  await expect(password).toHaveAttribute("type", "text");
  await page.getByRole("button", { name: "Скрыть пароль" }).click();
  await expect(password).toHaveAttribute("type", "password");
  await signUp(page, email, "ж".repeat(8));
  await finishSignUp(page, email);
  await expect(page).toHaveURL(/\/account/);
});

test("login: wrong password, then a double click on «Войти» sends one request", async ({ page, browser }) => {
  const email = `e2e-qa-login-${Date.now()}@example.test`;
  await page.goto("/register");
  await signUp(page, email, "надёжный-пароль");
  await finishSignUp(page, email);
  await expect(page).toHaveURL(/\/account/);

  const guest = await (await browser.newContext()).newPage();
  await guest.goto("/login");
  await guest.getByLabel("Почта").fill(email);
  await guest.getByLabel(/^Пароль/).fill("надёжный-пароль ");
  await guest.getByRole("button", { name: "Войти" }).click();
  await expect(guest.getByText("Неверная почта или пароль")).toBeVisible();
  await expect(guest).toHaveURL(/\/login/);
  await guest.getByLabel(/^Пароль/).fill("надёжный-пароль");
  const sent = await countRequests(guest, "POST", "/api/auth/login", async () => {
    await guest.getByRole("button", { name: "Войти" }).dblclick();
    await expect(guest).toHaveURL(/\/account/);
  });
  expect(sent).toBe(1);
  await guest.context().close();
});

test("party card modal: Escape closes, pasted INN keeps all digits, 500-character limit, one request on a double click", async ({ page }) => {
  await page.goto("/register");
  const cardEmail = `e2e-qa-card-${Date.now()}@example.test`;
  await signUp(page, cardEmail, "надёжный-пароль");
  await finishSignUp(page, cardEmail);
  await expect(page).toHaveURL(/\/account/);
  await page.goto("/account/cards");
  const dialog = page.getByRole("dialog", { name: "Новая карточка" });

  await page.getByRole("button", { name: "Новая карточка" }).click();
  await expect(dialog).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  await page.getByRole("button", { name: "Новая карточка" }).click();
  await expect(dialog).toBeVisible();
  // Real text insertion, as a paste: the old native maxLength=12 cut
  // «ИНН 7707083893» to «ИНН 77070838» before the digit filter.
  await dialog.getByLabel("ИНН").focus();
  await page.keyboard.insertText("ИНН 7707083893");
  await expect(dialog.getByLabel("ИНН")).toHaveValue("7707083893");
  await dialog.getByLabel("Полное наименование").fill("Ж".repeat(501));
  await expect(dialog.getByLabel("Полное наименование")).toHaveValue("Ж".repeat(500));
  await dialog.getByLabel("Краткое наименование").fill("ООО «Ж» 🎄 <b>");

  const sent = await countRequests(page, "POST", "/api/parties", async () => {
    await dialog.getByRole("button", { name: "Создать карточку" }).dblclick();
    await expect(dialog).toBeHidden();
  });
  expect(sent).toBe(1);
  // Shown as text, not markup.
  await expect(page.getByText("ООО «Ж» 🎄 <b>")).toBeVisible();
});

test("help widget: the message stops at 2000 characters, Escape closes", async ({ page }) => {
  const r = await page.request.get("/api/support/config");
  test.skip(!(r.ok() && (await r.json()).enabled === true), "requests are off on this server");
  await page.goto("/");
  await page.getByRole("button", { name: "Помощь", exact: true }).click();
  const widget = page.getByRole("dialog", { name: "Помощь" });
  await widget.getByRole("button", { name: "Проблема с сайтом" }).click();
  await widget.getByRole("button", { name: "Другое" }).click();
  await widget.getByLabel("Опишите вопрос").fill("я".repeat(2001));
  await expect(widget.getByLabel("Опишите вопрос")).toHaveValue("я".repeat(2000));
  await widget.getByLabel("Опишите вопрос").focus();
  await page.keyboard.press("Escape");
  await expect(widget).toBeHidden();
});

test("calculator 395: a double click on «Рассчитать» sends one request", async ({ page }) => {
  await page.goto("/calculator");
  await page.getByLabel("Сумма долга, ₽").fill("100 000");
  await page.getByLabel("Начало просрочки").fill("2024-01-10");
  const sent = await countRequests(page, "POST", "/api/calc/395", async () => {
    await page.getByRole("button", { name: "Рассчитать" }).dblclick();
    await expect(page.getByTestId("calc-total")).toBeVisible();
  });
  expect(sent).toBe(1);
  // The upper bound: 10 000 000 000,01 ₽ is refused in the browser.
  await page.getByLabel("Сумма долга, ₽").fill("10000000000,01");
  await page.getByRole("button", { name: "Рассчитать" }).click();
  await expect(page.getByText(/Укажите сумму долга от 0,01 до 10 000 000 000/)).toBeVisible();
});

test("state duty: «1e6» is not a claim price, «250 000» with no-break spaces is", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  const sum = page.getByTestId("duty-result");
  const box = page.getByRole("tabpanel", { name: "Госпошлина" }).getByRole("textbox");
  await box.fill("1e6");
  await expect(sum).toContainText("Введите цену иска");
  await box.fill("250\u00a0000");
  await expect(sum).toContainText("8 500 ₽");
});

test("person card: a foreign passport is refused as an RF passport, saved as a foreign document", async ({ page }) => {
  await page.goto("/register");
  const foreignEmail = `e2e-qa-foreign-${Date.now()}@example.test`;
  await signUp(page, foreignEmail, "надёжный-пароль");
  await finishSignUp(page, foreignEmail);
  await expect(page).toHaveURL(/\/account/);
  await page.goto("/account/cards");
  await page.getByRole("button", { name: "Новая карточка" }).click();
  const dialog = page.getByRole("dialog", { name: "Новая карточка" });
  await dialog.getByRole("radio", { name: "Физическое лицо" }).click();
  await dialog.getByLabel("ФИО").fill("John Smith");
  await dialog.getByLabel("Паспорт РФ: серия и номер").fill("AB 1234567");
  await dialog.getByRole("button", { name: "Создать карточку" }).click();
  // The server's error lands under the field.
  await expect(dialog.getByLabel("Паспорт РФ: серия и номер")).toHaveAttribute("aria-invalid", "true");
  await dialog.getByRole("checkbox", { name: "Иностранный документ" }).check();
  await expect(dialog.getByLabel("Документ, удостоверяющий личность")).toHaveValue("AB 1234567");
  await dialog.getByRole("button", { name: "Создать карточку" }).click();
  await expect(dialog).toBeHidden();
  await expect(page.getByText("John Smith")).toBeVisible();
});
