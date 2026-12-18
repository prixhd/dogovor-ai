import { execFile } from "node:child_process";
import { promisify } from "node:util";
import path from "node:path";
import { enrollMfa, expect, gotoRedirecting, grantRole, mailToken, newReadyPage, signUpApi, test, totp, type Browser, type Page, type Role } from "./fixtures";

const runFile = promisify(execFile);

const password = "e2e-admin-password";
const stamp = Date.now();
const userEmail = `e2e-user-${stamp}@example.test`;
const adminEmail = `e2e-admin-${stamp}@example.test`;
const editorEmail = `e2e-editor2fa-${stamp}@example.test`;

async function register(browser: Browser, email: string): Promise<Page> {
  const page = await newReadyPage(browser);
  await signUpApi(page, email, password);
  return page;
}

function grantAdmin(email: string, role: Role = "admin") {
  grantRole(email, role);
}

/**
 * Ages the admin's 2FA confirmation past 12 hours, straight in the dev database.
 * The account is found by id: email is encrypted in the database (09.12).
 */
async function expireMfa(page: Page) {
  const me = (await (await page.request.get("/api/auth/me")).json()) as { user: { id: string } };
  if (!/^[0-9a-f-]{36}$/.test(me.user.id)) throw new Error(`unexpected user id: ${me.user.id}`);
  const sql = `UPDATE sessions SET mfa_at = now() - interval '13 hours' WHERE user_id = '${me.user.id}'`;
  await devSql(sql);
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

  // The admin area asks for the second factor first: scan, confirm, keep the backup codes.
  // Enrolment opens only through the one-time link sent to the account's email (09.12).
  await expect(admin.getByRole("heading", { name: "Двухфакторный вход" })).toBeVisible();
  const linkAsked = Date.now();
  await admin.getByRole("button", { name: "Отправить ссылку на почту" }).click();
  await expect(admin.getByText("Письмо со ссылкой отправлено")).toBeVisible();
  await admin.goto(`/admin?token=${await mailToken(adminEmail, /двухфакторного/, linkAsked)}`);
  await admin.getByRole("button", { name: "Подключить" }).click();
  const secret = (await admin.getByTestId("mfa-secret").textContent())!.trim();
  await expect(admin.getByRole("img", { name: "QR-код для приложения-аутентификатора" })).toBeVisible();
  await admin.getByLabel("Код из приложения").fill(totp(secret));
  await admin.getByRole("button", { name: "Подтвердить" }).click();
  await expect(admin.getByTestId("mfa-backup-codes").locator("li")).toHaveCount(10);
  const proceed = admin.getByRole("button", { name: "Продолжить" });
  await expect(proceed).toBeDisabled();
  await admin.getByLabel("Коды сохранены в надёжном месте").check();
  await proceed.click();
  await expect(admin.getByTestId("admin-totals").locator(":scope > div")).toHaveCount(4);

  // The 12-hour confirmation runs out mid-work: the code screen covers the
  // page, and what was typed there survives.
  await admin.getByRole("link", { name: "Пользователи" }).click();
  const search = admin.getByLabel("Поиск по почте или имени");
  // Wait for the (debounced) search of the first text to finish before the
  // confirmation expires: otherwise that search hits the expiry first, the code
  // screen opens before the next keystroke and the page under it is inert.
  const firstSearch = admin.waitForResponse((r) => r.url().includes("/api/admin/users?q=") && decodeURIComponent(r.url()).includes("набранный текст"));
  await search.fill("набранный текст");
  await firstSearch;
  await expireMfa(admin);
  await search.fill(userEmail);
  const overlay = admin.getByRole("dialog", { name: "Подтверждение входа" });
  await expect(overlay.getByText("Подтверждение входа истекло")).toBeVisible();
  await overlay.getByLabel("Код из приложения").fill(totp(secret, 1));
  await overlay.getByRole("button", { name: "Войти в админку" }).click();
  await expect(overlay).toHaveCount(0);
  await expect(search).toHaveValue(userEmail);
  // The failed search is repeated by changing it: the list loads again.
  await search.fill("");
  await expect(admin.getByRole("row", { name: new RegExp(adminEmail) })).toHaveCount(1);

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

  await gotoRedirecting(user, "/account");
  await expect(user).toHaveURL(/\/login/);
  await user.getByLabel("Почта").fill(userEmail);
  await user.getByLabel(/^Пароль/).fill(password);
  await user.getByRole("button", { name: "Войти" }).click();
  await expect(user.getByText("Аккаунт заблокирован. Напишите в поддержку")).toBeVisible();

  // An editor who lost the phone: the admin resets their 2FA and they are signed out.
  const editor = await register(browser, editorEmail);
  grantAdmin(editorEmail, "editor");
  await enrollMfa(editor);
  await admin.getByRole("link", { name: "Пользователи" }).click();
  await admin.getByLabel("Поиск по почте или имени").fill(editorEmail);
  const editorRow = admin.getByRole("row", { name: new RegExp(editorEmail) });
  await expect(editorRow.getByText("включена")).toBeVisible();
  await admin.getByRole("button", { name: `Сбросить 2FA ${editorEmail}` }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "Сбросить 2FA" }).click();
  await expect(admin.getByText(/2FA сброшена/)).toBeVisible();
  await expect(editorRow.getByText("нет")).toBeVisible();
  await gotoRedirecting(editor, "/account");
  await expect(editor).toHaveURL(/\/login/);
});

/** Bounded, asynchronous fixture SQL keeps the test timer responsive. */
async function devSql(sql: string): Promise<string> {
  const { stdout } = await runFile("docker", ["compose", "-f", path.resolve(__dirname, "../../../infra/docker-compose.yml"), "exec", "-T", "-e", "PGOPTIONS=-c statement_timeout=10000", "postgres", "psql", "-U", "dogovor", "-d", "dogovor", "-v", "ON_ERROR_STOP=1", "-Atc", sql], { timeout: 20_000, killSignal: "SIGKILL", encoding: "utf8" });
  return stdout;
}

// The check's dates as SQL literals, to put back after a test that fakes a
// check: «'2026-12-06 …', NULL, NULL».
const checkDates = `quote_nullable(checked_at) || ', ' || quote_nullable(seen_at) || ', ' || quote_nullable(matched_at)`;

// Alik's edits, part 2, item 6: the daily check found other requisites on
// the court's slip; an admin compares them and accepts the court's.
test("admin: duty requisites, a change found by the check is accepted", async ({ browser }) => {
  const email = `e2e-req-${Date.now()}@example.test`;
  const admin = await register(browser, email);
  grantAdmin(email);
  await admin.goto("/admin");
  await enrollMfa(admin);
  // The check "read" OKTMO 45000000 on the Moscow court's slip; checked_at
  // now keeps the dev server's own check from asking the court meanwhile,
  // and the dates go back after, so it checks again on its own schedule.
  const dates = (await devSql(`SELECT ${checkDates} FROM duty_requisites WHERE court = 'msk'`)).trim();
  try {
    await devSql(`UPDATE duty_requisites SET seen = jsonb_set(ours, '{oktmo}', '"45000000"'), status = 'mismatch', checked_at = now(), seen_at = now() WHERE court = 'msk'`);
    await admin.goto("/admin/duty-requisites");
    const mo = admin.getByRole("region", { name: "Арбитражный суд Московской области" });
    const msk = admin.getByRole("region", { name: "Арбитражный суд г. Москвы" });
    await expect(mo).toContainText("Совпадают");
    await expect(msk).toContainText("Изменились — квитанция отключена");
    const oktmo = msk.getByRole("row", { name: /ОКТМО/ });
    await expect(oktmo).toContainText("45914000");
    await expect(oktmo).toContainText("45000000");
    await expect(oktmo).toHaveAttribute("data-diff", "true");
    await expect(msk.getByRole("row", { name: /ИНН/ })).toHaveAttribute("data-diff", "false");
    await msk.getByRole("button", { name: "Принять реквизиты суда" }).click();
    await admin.getByRole("dialog").getByRole("button", { name: "Принять" }).click();
    await expect(msk).toContainText("Совпадают");
    expect((await devSql(`SELECT ours->>'oktmo' FROM duty_requisites WHERE court = 'msk'`)).trim()).toBe("45000000");
  } finally {
    await devSql(`UPDATE duty_requisites SET ours = jsonb_set(ours, '{oktmo}', '"45914000"'), seen = NULL, status = 'ok', fail_count = 0, (checked_at, seen_at, matched_at) = (${dates}) WHERE court = 'msk'`);
  }
});

// Owner, 06.12 (variant «А: с подтверждением»): the daily check read other
// rates on the court's calculator; the calculator warns people until an
// admin compares them and applies the court's.
test("admin: duty rates, a change on the court's calculator is applied", async ({ browser }) => {
  const email = `e2e-rates-${Date.now()}@example.test`;
  const admin = await register(browser, email);
  grantAdmin(email);
  await admin.goto("/admin");
  await enrollMfa(admin);
  const before = (await devSql(`SELECT ours::text FROM duty_rates`)).trim();
  const dates = (await devSql(`SELECT ${checkDates} FROM duty_rates`)).trim();
  // The court "raised" the cassation fee for organisations to 60 000 ₽.
  try {
    await devSql(`UPDATE duty_rates SET seen = jsonb_build_object('arbitration', ours->'arbitration', 'fixed', jsonb_set(ours->'fixed', '{cassation,org}', '60000')), status = 'mismatch', checked_at = now(), seen_at = now()`);
    await admin.goto("/admin/duty-requisites");
    const panel = admin.getByRole("region", { name: "Ставки арбитражного суда" });
    await expect(panel).toContainText("Изменились — калькулятор предупреждает людей");
    const cassation = panel.getByRole("row", { name: /Кассация/ });
    await expect(cassation).toHaveAttribute("data-diff", "true");
    await expect(cassation).toContainText("20 000 ₽ / 50 000 ₽");
    await expect(cassation).toContainText("20 000 ₽ / 60 000 ₽");
    await expect(panel.getByRole("row", { name: /Апелляция/ })).toHaveAttribute("data-diff", "false");
    await panel.getByRole("button", { name: "Применить ставки суда" }).click();
    await admin.getByRole("dialog").getByRole("button", { name: "Применить" }).click();
    await expect(panel).toContainText("Совпадают");
    expect((await devSql(`SELECT ours->'fixed'->'cassation'->>'org' FROM duty_rates`)).trim()).toBe("60000");
  } finally {
    await devSql(`UPDATE duty_rates SET ours = '${before}'::jsonb, seen = NULL, status = 'ok', fail_count = 0, confirmed_by = NULL, confirmed_at = NULL, (checked_at, seen_at, matched_at) = (${dates})`);
  }
});
