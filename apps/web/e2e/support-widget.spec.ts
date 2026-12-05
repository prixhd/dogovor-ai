import { expect, signUp, test, type Page } from "./fixtures";

// Owner, 05.12: every help button opens one widget on the site; nobody is
// sent to Telegram. The widget exists only when the API takes requests.
async function supportOn(page: Page) {
  const r = await page.request.get("/api/support/config");
  return r.ok() && (await r.json()).enabled === true;
}

function widget(page: Page) {
  return page.getByRole("dialog", { name: "Помощь" });
}

async function openHelp(page: Page) {
  await page.getByRole("button", { name: "Помощь", exact: true }).click();
  await expect(widget(page)).toContainText("С чем помочь?");
}

test("help widget: a guest writes to support and leaves an email", async ({ page }) => {
  test.skip(!(await supportOn(page)), "requests are off on this server");
  await page.goto("/");
  await openHelp(page);
  await widget(page).getByRole("button", { name: "Проблема с сайтом" }).click();
  await expect(widget(page)).toContainText("Что случилось?");
  await widget(page).getByRole("button", { name: "Не могу войти" }).click();
  await widget(page).getByLabel("Опишите вопрос").fill("коротко");
  const email = `e2e-help-${Date.now()}@example.test`;
  await widget(page).getByLabel("Почта для ответа").fill(email);
  await widget(page).getByRole("button", { name: "Отправить" }).click();
  await expect(widget(page)).toContainText("Напишите хотя бы 10 символов");
  await widget(page).getByLabel("Опишите вопрос").fill("Не приходит письмо для входа уже час");
  await widget(page).getByRole("button", { name: "Отправить" }).click();
  await expect(widget(page)).toContainText(`Отправлено. Ответ придёт на ${email}`);
});

test("help widget: a guest is asked to sign in before writing to the lawyer", async ({ page }) => {
  test.skip(!(await supportOn(page)), "requests are off on this server");
  await page.goto("/");
  await openHelp(page);
  await widget(page).getByRole("button", { name: "Вопрос юристу" }).click();
  await expect(widget(page)).toContainText("Что нужно?");
  await widget(page).getByRole("button", { name: "Составить документ" }).click();
  await expect(widget(page)).toContainText("Войдите, чтобы написать юристу");
  await expect(widget(page).getByRole("link", { name: "Войти" })).toHaveAttribute("href", /\/login\?next=/);
  await widget(page).getByRole("button", { name: "Назад" }).click();
  await expect(widget(page)).toContainText("Что нужно?");
});

test("help widget: a signed-in user writes to the lawyer and sees the thread", async ({ page }) => {
  test.skip(!(await supportOn(page)), "requests are off on this server");
  await page.goto("/register");
  await signUp(page, `e2e-help-u-${Date.now()}@example.test`, "e2e-help-password");
  await expect(page).toHaveURL(/\/account/);
  await page.goto("/lawyer");
  await page.getByRole("main").getByRole("button", { name: "Написать юристу" }).click();
  await expect(widget(page)).toContainText("Что нужно?");
  await widget(page).getByRole("button", { name: "Судебные документы" }).click();
  await expect(widget(page).getByLabel("Почта для ответа")).toHaveCount(0);
  await widget(page).getByLabel("Опишите вопрос").fill("Нужно исковое заявление о взыскании долга");
  await widget(page).getByRole("button", { name: "Отправить" }).click();
  await expect(widget(page).getByTestId("lawyer-thread")).toContainText("Нужно исковое заявление о взыскании долга");
  await page.goto("/account/lawyer");
  await expect(page.getByRole("button", { name: /Вопрос юристу: Судебные документы/ })).toBeVisible();
});

test("help widget: contacts are copied with one click", async ({ page, context }) => {
  test.skip(!(await supportOn(page)), "requests are off on this server");
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/");
  await openHelp(page);
  await widget(page).getByRole("button", { name: "Контакты" }).click();
  await expect(widget(page)).toContainText("Напишите или позвоните сами");
  const block = widget(page).getByTestId("copy-block").first();
  test.skip((await block.count()) === 0, "no contacts on this server");
  await block.click();
  await expect(block).toContainText("Скопировано");
  const value = (await block.getAttribute("data-value")) ?? "";
  expect(await page.evaluate(() => navigator.clipboard.readText())).toBe(value);
});

test("no links to Telegram, phone or mail anywhere on the site", async ({ page }) => {
  for (const path of ["/", "/lawyer", "/court", "/check", "/contacts", "/c/trudovoy-dogovor"]) {
    const r = await page.goto(path);
    if (r?.status() === 404) continue;
    await expect(page.locator('a[href^="https://t.me"], a[href^="tg:"], a[href^="tel:"], a[href^="mailto:"]')).toHaveCount(0);
  }
});

test("help widget: the keyboard keeps working between steps", async ({ page }) => {
  test.skip(!(await supportOn(page)), "requests are off on this server");
  await page.goto("/");
  await openHelp(page);
  await widget(page).getByRole("button", { name: "Проблема с сайтом" }).click();
  await expect(widget(page)).toContainText("Что случилось?");
  // Focus stays in the widget after a step, so Escape still closes it…
  expect(await widget(page).evaluate((el) => el.contains(document.activeElement))).toBe(true);
  await page.keyboard.press("Escape");
  await expect(widget(page)).toHaveCount(0);
  // …and goes back to the button that opened it.
  await expect(page.getByRole("button", { name: "Помощь", exact: true })).toBeFocused();
});
