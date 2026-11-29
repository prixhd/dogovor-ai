import { execFileSync } from "node:child_process";
import path from "node:path";
import { expect, test, type Browser, type Page } from "@playwright/test";

const password = "e2e-admin-password";
const stamp = Date.now();
const userEmail = `e2e-user-${stamp}@example.test`;
const adminEmail = `e2e-admin-${stamp}@example.test`;

async function register(browser: Browser, email: string): Promise<Page> {
  const page = await (await browser.newContext()).newPage();
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel("Пароль").fill(password);
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);
  return page;
}

function grantAdmin(email: string) {
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", "admin"], {
    cwd: path.resolve(__dirname, "../../api"),
    env: process.env,
    stdio: "pipe",
  });
}

test("admin: roles, 404 for users, role change with audit, blocking", async ({ browser }) => {
  // A regular user sees no admin entry and gets 404 on /admin.
  const user = await register(browser, userEmail);
  await expect(user.getByRole("link", { name: "Админка" })).toHaveCount(0);
  await user.goto("/admin");
  await expect(user.getByText("404")).toBeVisible();

  // A second user becomes admin through the console command.
  const admin = await register(browser, adminEmail);
  grantAdmin(adminEmail);
  await admin.reload();
  await admin.getByRole("link", { name: "Админка" }).click();
  await expect(admin).toHaveURL(/\/admin$/);
  await expect(admin.getByTestId("admin-totals").locator(":scope > div")).toHaveCount(4);

  // Find the first user and make them a lawyer; the audit log records it.
  await admin.getByRole("link", { name: "Пользователи" }).click();
  await admin.getByLabel("Поиск по почте или имени").fill(userEmail);
  const row = admin.getByRole("row", { name: new RegExp(userEmail) });
  await expect(row).toHaveCount(1);
  await admin.getByLabel(`Роль ${userEmail}`).selectOption("lawyer");
  await expect(admin.getByText("Роль изменена: Юрист")).toBeVisible();
  await admin.getByRole("link", { name: "Журнал" }).click();
  // Other specs write to the shared audit log in parallel: find this change by its actor (this admin).
  await expect(admin.getByRole("row").filter({ hasText: "Смена роли" }).filter({ hasText: adminEmail })).toHaveCount(1);

  // Block the first user: their session ends and sign-in is refused.
  await admin.getByRole("link", { name: "Пользователи" }).click();
  await admin.getByLabel("Поиск по почте или имени").fill(userEmail);
  await expect(admin.getByRole("row", { name: new RegExp(userEmail) })).toHaveCount(1);
  await admin.getByRole("row", { name: new RegExp(userEmail) }).getByRole("button", { name: "Заблокировать" }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "Заблокировать" }).click();
  await expect(admin.getByText("Пользователь заблокирован")).toBeVisible();

  await user.goto("/account");
  await expect(user).toHaveURL(/\/login/);
  await user.getByLabel("Почта").fill(userEmail);
  await user.getByLabel("Пароль").fill(password);
  await user.getByRole("button", { name: "Войти" }).click();
  await expect(user.getByText("Аккаунт заблокирован. Напишите в поддержку")).toBeVisible();
});
