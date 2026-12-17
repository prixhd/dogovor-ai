import { enrollMfa, expect, grantRole, mailToken, signUpApi, test, totp, type Page } from "./fixtures";

// Use the project page fixture with its iPhone device context.

async function fits(page: Page) {
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth + 1), "the page fits the phone; tables may scroll internally").toBe(true);
}

async function staff(page: Page) {
  const email = `e2e-mobile-admin-${Date.now()}@example.test`;
  await signUpApi(page, email, "e2e-mobile-admin-password");
  grantRole(email, "admin");
  await enrollMfa(page);
  await page.goto("/admin");
  return email;
}

async function menu(page: Page, name: string) {
  await page.getByRole("button", { name: "Открыть меню", exact: true }).click();
  const drawer = page.getByRole("dialog", { name: "Меню админки" });
  await drawer.getByRole("link", { name, exact: true }).click();
  await expect(drawer).not.toBeVisible();
}

for (const width of [360, 390]) {
  test.describe(`admin phone ${width}px`, () => {
    test.use({ viewport: { width, height: 844 } });

    test("mobile admin: enrolment, menu focus and user search", async ({ page }, testInfo) => {
      const email = `e2e-mobile-mfa-${Date.now()}@example.test`;
      await signUpApi(page, email, "e2e-mobile-admin-password");
      grantRole(email, "admin");
      await page.goto("/admin");
      await expect(page.getByRole("heading", { name: "Двухфакторный вход" })).toBeVisible();
      await fits(page);
      const asked = Date.now();
      await page.getByRole("button", { name: "Отправить ссылку на почту" }).click();
      await expect(page.getByText("Письмо со ссылкой отправлено")).toBeVisible();
      await page.goto(`/admin?token=${await mailToken(email, /двухфакторного/, asked)}`);
      await page.getByRole("button", { name: "Подключить", exact: true }).click();
      const secret = (await page.getByTestId("mfa-secret").textContent())!.trim();
      await expect(page.getByRole("img", { name: "QR-код для приложения-аутентификатора" })).toBeVisible();
      await fits(page);
      await page.getByLabel("Код из приложения").fill(totp(secret));
      await page.getByRole("button", { name: "Подтвердить", exact: true }).click();
      await expect(page.getByTestId("mfa-backup-codes").locator("li")).toHaveCount(10);
      await page.getByLabel("Коды сохранены в надёжном месте").check();
      await page.getByRole("button", { name: "Продолжить", exact: true }).click();
      await expect(page.getByTestId("admin-totals")).toBeVisible();
      const opener = page.getByRole("button", { name: "Открыть меню", exact: true });
      await opener.click();
      const drawer = page.getByRole("dialog", { name: "Меню админки" });
      await expect(drawer).toBeVisible();
      await page.keyboard.press("Escape");
      await expect(drawer).not.toBeVisible();
      await expect(opener).toBeFocused();
      await opener.click();
      await drawer.getByRole("button", { name: "Закрыть меню", exact: true }).click();
      await expect(drawer).not.toBeVisible();
      await menu(page, "Пользователи");
      await page.getByLabel("Поиск по почте или имени").fill(email);
      await expect(page.getByRole("row", { name: new RegExp(email) })).toHaveCount(1);
      await fits(page);
      await page.screenshot({ path: testInfo.outputPath("mobile-admin-users.png"), fullPage: true });
    });

    test("mobile admin: edit a separate template draft", async ({ page }, testInfo) => {
      await staff(page);
      await menu(page, "Шаблоны");
      await page.getByLabel("Поиск шаблона").fill("zaym");
      await page.getByRole("button", { name: "Дублировать zaym", exact: true }).click();
      const slug = `zaym-e2e-${Date.now()}`;
      await page.getByLabel("Адрес нового шаблона (slug)").fill(slug);
      await page.getByRole("button", { name: "Создать копию" }).click();
      await expect(page).toHaveURL(new RegExp(`/admin/templates/${slug}$`));
      await page.locator(".cm-content").click();
      await page.keyboard.press("ControlOrMeta+End");
      await page.getByRole("button", { name: "Вставить пункт" }).click();
      await expect(page.getByTestId("template-preview")).toContainText("Текст нового пункта");
      await page.getByRole("button", { name: "Сохранить версию" }).click();
      await expect(page.getByText("Версия сохранена")).toBeVisible();
      await fits(page);
      await page.screenshot({ path: testInfo.outputPath("mobile-admin-template.png"), fullPage: true });
    });

    test("mobile admin: open and answer its own support request", async ({ page }, testInfo) => {
      await staff(page);
      const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
      const created = await page.request.post("/api/support/requests", {
        data: { topic: "support", category: "login", message: "Мобильная проверка обращения" },
        headers: { Origin: new URL(page.url()).origin, "X-CSRF-Token": csrf },
      });
      expect(created.status()).toBe(201);
      const { request } = await created.json() as { request: { id: string } };
      await menu(page, "Обращения");
      await page.getByRole("group", { name: "Тема" }).getByRole("button", { name: "Сайт", exact: true }).click();
      await page.locator(`a[href="/admin/lawyer/${request.id}"]`).click();
      await expect(page.getByTestId("admin-thread")).toContainText("Мобильная проверка обращения");
      await page.getByLabel("Ответ", { exact: true }).fill("Ответ с мобильного экрана");
      await page.getByRole("button", { name: "Ответить", exact: true }).click();
      await expect(page.getByTestId("admin-thread")).toContainText("Ответ с мобильного экрана");
      await fits(page);
      await page.screenshot({ path: testInfo.outputPath("mobile-admin-request.png"), fullPage: true });
    });
  });
}
