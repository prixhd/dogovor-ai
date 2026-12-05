import { execFileSync } from "node:child_process";
import path from "node:path";
import { enrollMfa, expect, signUp, test } from "./fixtures";

test("calculator: reference example, payment, copy and DOCX", async ({ page, context }) => {
  await context.grantPermissions(["clipboard-read", "clipboard-write"]);
  await page.goto("/calculator");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Калькуляторы для споров");

  // Reference: 100 000 ₽ for 2024 → 17 500,01 ₽ in 4 periods.
  await page.getByLabel("Сумма долга, ₽").fill("100 000");
  await page.getByLabel("Начало просрочки").fill("2024-01-01");
  await page.getByLabel("По сегодняшний день").uncheck();
  await page.getByLabel("Окончание").fill("2024-12-31");
  await page.getByRole("button", { name: "Рассчитать" }).click();
  await expect(page.getByTestId("calc-total")).toContainText("17 500,01 ₽");
  const table = page.getByRole("table", { name: "Расчёт по периодам" });
  await expect(table.locator("tbody tr")).toHaveCount(4);
  await expect(table).toContainText("21 %");

  // A partial payment lowers the interest.
  await page.getByRole("group", { name: "Частичные оплаты" }).getByRole("button", { name: "Добавить" }).click();
  await page.getByLabel("Частичные оплаты: дата 1").fill("2024-06-30");
  await page.getByLabel("Частичные оплаты: сумма 1").fill("50 000");
  await page.getByRole("button", { name: "Рассчитать" }).click();
  await expect(page.getByTestId("calc-total")).not.toContainText("17 500,01 ₽");
  await expect(table.locator("tbody tr")).toHaveCount(5);

  // Copy and download.
  await page.getByRole("button", { name: "Скопировать расчёт" }).click();
  expect(await page.evaluate(() => navigator.clipboard.readText())).toContain("Итого проценты:");
  const [dl] = await Promise.all([page.waitForEvent("download"), page.getByRole("button", { name: "Скачать DOCX" }).click()]);
  expect(dl.suggestedFilename()).toMatch(/\.docx$/);

  // Before 01.08.2016 is refused with an explanation.
  await page.getByLabel("Начало просрочки").fill("2015-01-01");
  await page.getByRole("button", { name: "Рассчитать" }).click();
  await expect(page.locator('p[role="alert"]')).toContainText("с 01.08.2016");
});

test("calculator: admin adds and removes a key rate", async ({ page }) => {
  const email = `e2e-rates-${Date.now()}@example.test`;
  await page.goto("/register");
  await signUp(page, email, "e2e-rates-password");
  await expect(page).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", "admin"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await enrollMfa(page);

  // A rate ~300 days ahead (the admin accepts up to a year), removed in finally.
  const d = new Date(Date.now() + 300 * 864e5);
  const iso = d.toISOString().slice(0, 10);
  const ru = `${iso.slice(8, 10)}.${iso.slice(5, 7)}.${iso.slice(0, 4)}`;
  try {
    await page.goto("/admin/key-rates");
    await expect(page.getByRole("heading", { name: "Ключевые ставки" })).toBeVisible();
    await page.getByLabel("Действует с").fill(iso);
    await page.getByLabel("Ставка, % годовых").fill("9,5");
    await page.getByRole("button", { name: "Сохранить ставку" }).click();
    const table = page.getByRole("table", { name: "Ключевые ставки" });
    await expect(table.locator("tbody tr").first()).toContainText(ru);
    await expect(table.locator("tbody tr").first()).toContainText("9,5 %");
    // The first rate (01.08.2016) has no delete button.
    await expect(page.getByRole("button", { name: "Удалить ставку с 01.08.2016" })).toHaveCount(0);
    await page.getByRole("button", { name: `Удалить ставку с ${ru}` }).click();
    await page.getByRole("dialog").getByRole("button", { name: "Удалить" }).click();
    await expect(table).not.toContainText(ru);
  } finally {
    const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
    await page.request.delete(`/api/admin/key-rates/${iso}`, { headers: { "X-CSRF-Token": csrf } });
  }
});

test("calculator fits a phone screen with a result", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 780 });
  await page.goto("/calculator");
  await page.getByLabel("Сумма долга, ₽").fill("100 000");
  await page.getByLabel("Начало просрочки").fill("2024-01-01");
  await page.getByRole("button", { name: "Рассчитать" }).click();
  await expect(page.getByTestId("calc-total")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});

// State duty (client's edits of 02.12): arts. 333.19 and 333.21 of the Tax Code.
test("calculator: state duty for a claim and a court order", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await expect(page.getByRole("tab", { name: "Госпошлина" })).toHaveAttribute("aria-selected", "true");
  const result = page.getByTestId("duty-result");
  await page.getByLabel("Цена иска, ₽").fill("250 000");
  await expect(result).toContainText("8 500 ₽");
  await expect(result).toContainText("ст. 333.19 НК РФ");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await expect(result).toContainText("17 500 ₽"); // 10 000 + 5% of 150 000
  await page.getByRole("button", { name: "Судебный приказ" }).click();
  await expect(result).toContainText("8 750 ₽"); // half of 17 500 (at least 8 000, art. 333.21 subp. 3)
  await expect(result).toContainText("ст. 333.21 НК РФ");
});
