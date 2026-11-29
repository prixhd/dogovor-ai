import { execFileSync } from "node:child_process";
import path from "node:path";
import { enrollMfa, expect, newReadyPage, test, type Browser, type Page } from "./fixtures";

const password = "e2e-templates-password";
const stamp = Date.now();
const copySlug = `zaym-e2e-${stamp}`;

async function staff(browser: Browser, email: string, role: string): Promise<Page> {
  const page = await newReadyPage(browser);
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel("Пароль").fill(password);
  await page.getByRole("checkbox", { name: /Принимаю/ }).check();
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", role], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await enrollMfa(page);
  await page.reload();
  return page;
}

test("templates: lawyer copies and reviews, admin publishes to the catalog", async ({ browser }) => {
  const lawyer = await staff(browser, `e2e-lawyer-${stamp}@example.test`, "lawyer");
  await lawyer.getByRole("link", { name: "Админка" }).click();
  await expect(lawyer).toHaveURL(/\/admin\/templates$/);

  // Copy the loan template under a new slug.
  await lawyer.getByRole("button", { name: "Дублировать zaym", exact: true }).click();
  await lawyer.getByLabel("Адрес нового шаблона (slug)").fill(copySlug);
  await lawyer.getByRole("button", { name: "Создать копию" }).click();
  await expect(lawyer).toHaveURL(new RegExp(`/admin/templates/${copySlug}$`));

  // Add a clause at the end of the body (CodeMirror renders only visible
  // lines, so jump to the document end instead of clicking a far line).
  await lawyer.locator(".cm-content").click();
  await lawyer.keyboard.press("ControlOrMeta+End");
  await lawyer.getByRole("button", { name: "Вставить пункт" }).click();
  await expect(lawyer.getByTestId("template-preview")).toContainText("Текст нового пункта");
  await expect(lawyer.getByTestId("diagnostics-ok")).toContainText("Ошибок нет");

  await lawyer.getByRole("button", { name: "Сохранить версию" }).click();
  await expect(lawyer.getByText("Версия сохранена")).toBeVisible();
  await lawyer.getByRole("button", { name: "Проверено" }).click();
  await expect(lawyer.getByTestId("version-status")).toHaveText("проверен");
  await expect(lawyer.getByRole("button", { name: "Опубликовать эту версию" })).toHaveCount(0);

  // The admin publishes the reviewed version.
  const admin = await staff(browser, `e2e-tadmin-${stamp}@example.test`, "admin");
  await admin.goto(`/admin/templates/${copySlug}`);
  await admin.getByRole("button", { name: "Опубликовать эту версию" }).click();
  await expect(admin.getByText(/Опубликована версия \d+/)).toBeVisible();

  await admin.goto("/catalog");
  const card = admin.locator(`a[href="/c/${copySlug}"]`).first();
  await expect(card).toBeVisible();
  await expect(card).not.toContainText("черновик");

  // Clean up: unpublish, the catalog no longer shows it.
  await admin.goto(`/admin/templates/${copySlug}`);
  await admin.getByRole("button", { name: "Снять с публикации" }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "Снять" }).click();
  await expect(admin.getByText("Шаблон снят с публикации")).toBeVisible();
  await admin.goto("/catalog");
  await expect(admin.locator(`a[href="/c/${copySlug}"]`)).toHaveCount(0);
});
