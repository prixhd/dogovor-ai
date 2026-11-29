import { execFileSync } from "node:child_process";
import path from "node:path";
import { enrollMfa, expect, readyPage, test } from "./fixtures";

const stamp = Date.now();
const copySlug = `zaym-hint-${stamp}`;
const hint = "Тестовое пояснение e2e к предмету договора";

test("clause hints: «?» opens on hover, keyboard and tap", async ({ page, browser }) => {
  // An admin publishes a copy of «zaym» with a hint on subject-1.
  const email = `e2e-hints-${stamp}@example.test`;
  await page.goto("/register");
  await page.getByLabel("Почта").fill(email);
  await page.getByLabel("Пароль").fill("e2e-hints-password");
  await page.getByRole("checkbox", { name: /Принимаю/ }).check();
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
  await expect(page).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", "admin"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await enrollMfa(page);

  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const headers = { "X-CSRF-Token": csrf };
  expect((await page.request.post("/api/admin/templates/zaym/duplicate", { data: { slug: copySlug }, headers })).status()).toBe(201);
  let published = false;
  try {
    const { source } = await (await page.request.get(`/api/admin/templates/${copySlug}`)).json();
    const withHint = (source as string)
      .split("\n")
      .map((l) => (/\{\s*id: subject-1,/.test(l) && !l.includes("hint:") ? l.replace(/\s*\}\s*$/, `, hint: "${hint}" }`) : l))
      .join("\n");
    const saved = await page.request.post(`/api/admin/templates/${copySlug}/versions`, { data: { source: withHint, baseVersion: 1 }, headers });
    expect(saved.status()).toBe(201);
    const version = (await saved.json()).version.version;
    expect((await page.request.post(`/api/admin/templates/${copySlug}/publish`, { data: { version, confirmUnreviewed: true }, headers })).status()).toBe(200);
    published = true;

    await page.goto(`/c/${copySlug}`);
    const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
    const button = sheet.getByRole("button", { name: /Пояснение к пункту 1\.1/ });
    const tooltip = sheet.getByRole("tooltip");

    // Hover shows it; the pointer can travel onto the tooltip; leaving closes it.
    await button.hover();
    await expect(tooltip).toHaveText(hint);
    await tooltip.hover();
    await page.waitForTimeout(500);
    await expect(tooltip).toHaveText(hint);
    await page.mouse.move(0, 0);
    await expect(tooltip).toHaveCount(0);

    // A click after hover pins it (it stays after the pointer leaves); a second click closes it.
    await button.hover();
    await button.click();
    await page.mouse.move(0, 0);
    await page.waitForTimeout(500);
    await expect(tooltip).toHaveText(hint);
    await button.click();
    await expect(tooltip).toHaveCount(0);

    // Keyboard: Tab focus opens, Enter keeps it open, Escape closes. Real key
    // presses are needed: a programmatic focus after a click is not :focus-visible.
    await page.mouse.move(0, 0);
    await button.focus();
    await page.keyboard.press("Shift+Tab");
    await expect(tooltip).toHaveCount(0);
    await page.keyboard.press("Tab");
    await expect(button).toBeFocused();
    await expect(tooltip).toHaveText(hint);
    await page.keyboard.press("Enter");
    await expect(tooltip).toHaveText(hint);
    await page.keyboard.press("Escape");
    await expect(tooltip).toHaveCount(0);

    // Phone: a tap opens it, a tap outside closes it.
    const phone = await browser.newContext({ viewport: { width: 360, height: 780 }, hasTouch: true, isMobile: true });
    try {
      const m = readyPage(await phone.newPage());
      await m.goto(`/c/${copySlug}`);
      await m.getByRole("tab", { name: "Документ" }).tap();
      const mSheet = m.getByRole("article", { name: "Предпросмотр документа" });
      await mSheet.getByRole("button", { name: /Пояснение к пункту 1\.1/ }).tap();
      await m.waitForTimeout(300);
      await expect(mSheet.getByRole("tooltip")).toHaveText(hint);
      await mSheet.getByRole("heading").first().tap();
      await expect(mSheet.getByRole("tooltip")).toHaveCount(0);
    } finally {
      await phone.close();
    }
  } finally {
    // The shared dev database must not keep a published test copy.
    if (published) expect((await page.request.post(`/api/admin/templates/${copySlug}/unpublish`, { headers })).status()).toBe(204);
  }
});
