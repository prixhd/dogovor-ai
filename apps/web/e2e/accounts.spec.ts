import { expect, hydrated, mailToken, newReadyPage, signUpApi, test, watchCsp } from "./fixtures";

test("accounts: confirm the address, reset the password, delete the account", async ({ page, browser }) => {
  const started = Date.now();
  const email = `e2e-acc-${started}@example.test`;
  const password = "e2e-accounts-password";

  // Registration needs the consent.
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel(/^Пароль/).fill(password);
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page.getByText("Нужно согласие с условиями")).toBeVisible();
  await page.getByRole("checkbox", { name: /Принимаю/ }).check();
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);

  // The cabinet reminds to confirm; the link from the email confirms.
  await expect(page.getByText("Подтвердите почту.")).toBeVisible();
  const verifyLink = `/verify?token=${await mailToken(email, /Подтвердите/, started)}`;
  // Opened without signing in (or by a mail scanner), the link confirms nothing.
  const stranger = await newReadyPage(browser);
  await stranger.goto(verifyLink);
  await expect(stranger.getByRole("link", { name: "Войти и подтвердить" })).toBeVisible();
  await stranger.context().close();
  await page.goto(verifyLink);
  await expect(page).toHaveURL(/\/verify$/); // the token left the address bar
  await page.getByRole("button", { name: "Подтвердить почту" }).click();
  await expect(page.getByRole("heading", { name: "Почта подтверждена" })).toBeVisible();
  await page.getByRole("link", { name: "В кабинет" }).click();
  await expect(page).toHaveURL(/\/account$/);
  await hydrated(page);
  await expect(page.getByText("Подтвердите почту.")).toHaveCount(0);

  // Forgotten password: the link from the email sets a new one.
  await Promise.all([page.waitForResponse((r) => r.url().endsWith("/api/auth/logout")), page.getByRole("button", { name: "Выйти" }).click()]);
  await page.goto("/login");
  await page.getByRole("link", { name: "Забыли пароль?" }).click();
  await expect(page).toHaveURL(/\/forgot$/, { timeout: 30_000 }); // first visit compiles the page in dev
  await hydrated(page); // a client-side navigation: wait until the form is live
  await page.getByLabel("Почта").fill(email);
  await page.getByRole("button", { name: "Отправить ссылку" }).click();
  await expect(page.getByRole("heading", { name: "Проверьте почту" })).toBeVisible();
  await page.goto(`/reset?token=${await mailToken(email, /Сброс пароля/, started)}`);
  await page.getByLabel(/^Новый пароль/).fill("e2e-accounts-new-password");
  await page.getByRole("button", { name: "Сохранить пароль" }).click();
  await expect(page.getByRole("heading", { name: "Пароль изменён" })).toBeVisible();
  await page.getByRole("link", { name: "Войти" }).click();
  await expect(page).toHaveURL(/\/login$/);
  await hydrated(page);
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel(/^Пароль/).fill("e2e-accounts-new-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page).toHaveURL(/\/account/);

  // Deleting the account asks for the password and removes it for good.
  await page.goto("/account/settings");
  await page.getByRole("button", { name: "Удалить аккаунт" }).click();
  const dialog = page.getByRole("dialog", { name: "Удалить аккаунт навсегда?" });
  await dialog.getByLabel(/^Пароль/).fill("e2e-accounts-new-password");
  await dialog.getByRole("button", { name: "Удалить навсегда" }).click();
  await expect(page).toHaveURL(/\/$/);
  await page.goto("/login");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel(/^Пароль/).fill("e2e-accounts-new-password");
  await page.getByRole("button", { name: "Войти", exact: true }).click();
  await expect(page.getByText("Неверная почта или пароль")).toBeVisible();
});

test("cookie notice: shown once, remembered after «Понятно»", async ({ browser }) => {
  // A plain context: the notice is not pre-dismissed here.
  const page = await (await browser.newContext()).newPage();
  const violations = watchCsp(page);
  await page.goto("/");
  const notice = page.getByRole("region", { name: "Уведомление о cookie" });
  await expect(notice).toBeVisible();
  await notice.getByRole("button", { name: "Понятно" }).click();
  await expect(notice).toHaveCount(0);
  await page.reload();
  await expect(page.getByRole("heading").first()).toBeVisible();
  await expect(notice).toHaveCount(0);
  expect(violations).toEqual([]);
});

// Web guidelines review 08.12: the phone menu of the cabinet is a modal
// panel: Escape closes it and focus goes back to the button that opened it.
test("cabinet phone menu: Escape closes it, focus returns to the button", async ({ page }) => {
  await page.setViewportSize({ width: 375, height: 740 });
  await signUpApi(page, `e2e-drawer-${Date.now()}@example.test`, "e2e-drawer-password");
  const opener = page.getByRole("button", { name: "Открыть меню" });
  await opener.click();
  const menu = page.getByRole("dialog", { name: "Меню кабинета" });
  await expect(menu.getByRole("link", { name: "Настройки" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(menu).toBeHidden();
  await expect(opener).toBeFocused();
  // The backdrop closes it too.
  await opener.click();
  await expect(menu).toBeVisible();
  await page.mouse.click(360, 400);
  await expect(menu).toBeHidden();
});
