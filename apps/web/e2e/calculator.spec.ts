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
  // The arbitration court lists its kinds of filing as on the court's site.
  await page.getByLabel("Вид заявления").selectOption({ label: "Заявление о выдаче судебного приказа" });
  await expect(result).toContainText("8 750 ₽"); // half of 17 500 (at least 8 000, art. 333.21 subp. 3)
  await expect(result).toContainText("ст. 333.21 НК РФ");
});

// Alik's edits, part 2, item 6: the arbitration kinds as on the court's
// site and a payment slip for the Moscow and Moscow region courts.
test("calculator: an appeal has no claim price and no slip of ours", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByLabel("Вид заявления").selectOption({ label: "Апелляционная жалоба, а также кассационная жалоба на судебный приказ" });
  await expect(page.getByLabel("Цена иска, ₽")).toHaveCount(0);
  const result = page.getByTestId("duty-result");
  await expect(result).toContainText("10 000 ₽");
  await page.getByRole("button", { name: "Юридическое лицо" }).click();
  await expect(result).toContainText("30 000 ₽");
  await expect(page.getByText("Реквизиты для оплаты — на сайте суда, куда подаёте")).toBeVisible();
  await expect(page.getByRole("button", { name: "Квитанция для оплаты" })).toHaveCount(0);
});

test("calculator: a slip for the Moscow region court keeps the payer in the browser", async ({ page }) => {
  const sent: string[] = [];
  page.on("request", (r) => sent.push(r.url() + " " + (r.postData() ?? "")));
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByLabel("Цена иска, ₽").fill("1 000 000");
  await expect(page.getByTestId("duty-result")).toContainText("55 000 ₽");
  await page.getByRole("radio", { name: "Арбитражный суд Московской области" }).check();
  await page.getByRole("button", { name: "Квитанция для оплаты" }).click();
  const slip = page.getByTestId("duty-slip");
  await expect(slip).toContainText("45378000");
  await expect(slip).toContainText("Извещение");
  await expect(slip).toContainText("Реквизиты сверены с сайтом asmo.arbitr.ru");
  await page.getByLabel("ФИО плательщика").fill("Тестов Плательщик Иванович");
  await page.getByLabel("Ответчик").fill("ООО «Ромашка»");
  await expect(slip).toContainText("Тестов Плательщик Иванович");
  await expect(slip).toContainText("к ООО «Ромашка»");
  await expect(slip.getByRole("link", { name: "Квитанция на сайте суда" })).toHaveAttribute("href", "https://asmo.arbitr.ru/process/duty/invoice?gp=55000&sum=1000000");
  expect(sent.filter((x) => x.includes("Тестов") || x.includes(encodeURIComponent("Тестов")))).toEqual([]);

  // An organisation pays by a payment order: no paper form, copyable requisites.
  await page.getByRole("button", { name: "Юридическое лицо" }).click();
  await expect(slip).not.toContainText("Извещение");
  await expect(slip.getByTestId("copy-block").first()).toBeVisible();
  await expect(slip.getByRole("link", { name: "Образец платёжного поручения" })).toHaveAttribute("href", "https://asmo.arbitr.ru/process/duty/commission");

  // Another kind without our slip closes it.
  await page.getByLabel("Вид заявления").selectOption({ label: "Кассационная жалоба" });
  await expect(slip).toHaveCount(0);
});

test("calculator: another court gets only a hint", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByRole("radio", { name: "Другой суд" }).check();
  await expect(page.getByText("Реквизиты возьмите на сайте своего суда")).toBeVisible();
  await expect(page.getByRole("button", { name: "Квитанция для оплаты" })).toHaveCount(0);
});

test("calculator: a claim price with kopecks is printed with them on the slip", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByLabel("Цена иска, ₽").fill("1 000 000,50");
  await page.getByRole("radio", { name: "Арбитражный суд г. Москвы" }).check();
  await page.getByRole("button", { name: "Квитанция для оплаты" }).click();
  const slip = page.getByTestId("duty-slip");
  await expect(slip).toContainText("1 000 000 руб. 50 коп.");
  await expect(slip).toContainText("55 000 руб. 00 коп.");
});

test("calculator: the printed slip names the court and fits one page", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByLabel("Цена иска, ₽").fill("1 000 000");
  await page.getByRole("radio", { name: "Арбитражный суд г. Москвы" }).check();
  await page.getByRole("button", { name: "Квитанция для оплаты" }).click();
  await expect(page.locator(".print-slip")).toContainText("Арбитражный суд г. Москвы");
  // Hidden page parts must not take room on paper (no blank pages).
  const pdf = (await page.pdf({ format: "A4" })).toString("latin1");
  expect(pdf.match(/\/Type\s*\/Page[^s]/g)?.length).toBe(1);
});

// A slip made on the duty tab must not blank out printing the other tab:
// the slip-only print rule applies only while the slip is on screen.
test("calculator: printing the interest tab with a slip on the duty tab prints the page", async ({ page }) => {
  await page.goto("/calculator?tab=duty");
  await page.getByRole("button", { name: "Арбитражный суд" }).click();
  await page.getByLabel("Цена иска, ₽").fill("1 000 000");
  await page.getByRole("radio", { name: "Арбитражный суд г. Москвы" }).check();
  await page.getByRole("button", { name: "Квитанция для оплаты" }).click();
  await expect(page.locator(".print-slip")).toContainText("Арбитражный суд г. Москвы");
  await page.getByRole("tab", { name: "Проценты по ст. 395 ГК РФ" }).click();
  await page.emulateMedia({ media: "print" });
  await expect(page.getByLabel("Сумма долга, ₽")).toBeVisible();
  await page.getByRole("tab", { name: "Госпошлина" }).click();
  // Back on the duty tab, printing gives the slip alone, as before.
  await expect(page.locator(".print-slip")).toBeVisible();
  await expect(page.getByRole("heading", { name: "Калькуляторы для споров" })).toBeHidden();
});
