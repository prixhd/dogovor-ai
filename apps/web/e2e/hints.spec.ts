import { execFileSync } from "node:child_process";
import path from "node:path";
import { expect, test } from "@playwright/test";

const stamp = Date.now();
const copySlug = `zaym-hint-${stamp}`;
const hint = "Тестовое пояснение e2e к предмету договора";

test("clause hints: «?» shows an explanation on hover and keyboard focus", async ({ page }) => {
  // An admin publishes a copy of «zaym» with a hint on subject-1.
  const email = `e2e-hints-${stamp}@example.test`;
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel("Пароль").fill("e2e-hints-password");
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", "admin"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });

  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const headers = { "X-CSRF-Token": csrf };
  expect((await page.request.post("/api/admin/templates/zaym/duplicate", { data: { slug: copySlug }, headers })).status()).toBe(201);
  const { source } = await (await page.request.get(`/api/admin/templates/${copySlug}`)).json();
  const withHint = (source as string)
    .split("\n")
    .map((l) => (/\{\s*id: subject-1,/.test(l) && !l.includes("hint:") ? l.replace(/\s*\}\s*$/, `, hint: "${hint}" }`) : l))
    .join("\n");
  const saved = await page.request.post(`/api/admin/templates/${copySlug}/versions`, { data: { source: withHint, baseVersion: 1 }, headers });
  expect(saved.status()).toBe(201);
  const version = (await saved.json()).version.version;
  expect((await page.request.post(`/api/admin/templates/${copySlug}/publish`, { data: { version }, headers })).status()).toBe(200);

  // Hover shows the explanation.
  await page.goto(`/c/${copySlug}`);
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  const button = sheet.getByRole("button", { name: /Пояснение к пункту 1\.1/ });
  await button.hover();
  await expect(sheet.getByRole("tooltip")).toHaveText(hint);
  await page.mouse.move(0, 0);
  await expect(sheet.getByRole("tooltip")).toHaveCount(0);

  // Keyboard: focus opens, Escape closes.
  await button.focus();
  await expect(sheet.getByRole("tooltip")).toHaveText(hint);
  await page.keyboard.press("Escape");
  await expect(sheet.getByRole("tooltip")).toHaveCount(0);

  // Clean up.
  expect((await page.request.post(`/api/admin/templates/${copySlug}/unpublish`, { headers })).status()).toBe(204);
});
