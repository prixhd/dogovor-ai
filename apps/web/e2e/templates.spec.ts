import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { enrollMfa, expect, grantRole, newReadyPage, signUpApi, test, type Browser, type Page, type Role } from "./fixtures";

const password = "e2e-templates-password";
const stamp = Date.now();
const copySlug = `zaym-e2e-${stamp}`;

async function staff(browser: Browser, email: string, role: Role): Promise<Page> {
  const page = await newReadyPage(browser);
  await signUpApi(page, email, password);
  grantRole(email, role);
  await enrollMfa(page);
  await page.reload();
  return page;
}

test("templates: YAML import creates a draft without publishing it", async ({ browser }) => {
  const lawyer = await staff(browser, `e2e-import-${stamp}@example.test`, "lawyer");
  const slug = `zaym-hint-${stamp}`;
  await lawyer.goto("/admin/templates");
  await lawyer.getByRole("button", { name: "Дублировать zaym", exact: true }).click();
  await lawyer.getByLabel("Адрес нового шаблона (slug)").fill(slug);
  await lawyer.getByRole("button", { name: "Создать копию" }).click();
  await expect(lawyer).toHaveURL(new RegExp(`/admin/templates/${slug}$`));
  const source = (await readFile(resolve(__dirname, "../../../templates/zaym.yaml"), "utf8"))
    .replace("slug: zaym", `slug: ${slug}`)
    .replace(/^title:.*$/m, 'title: "Договор для проверки импорта"');
  await expect(lawyer.getByRole("button", { name: "Импортировать YAML" })).toBeVisible();
  await lawyer.locator('input[type="file"]').setInputFiles({
    name: "template.yaml", mimeType: "application/yaml", buffer: Buffer.from(source),
  });
  await expect(lawyer.getByText("Файл сохранён как новый черновик", { exact: false })).toBeVisible();
  await expect(lawyer.getByRole("heading", { name: "Договор для проверки импорта" })).toBeVisible();
  await expect(lawyer.getByTestId("version-status")).toHaveText("черновик");
  expect((await lawyer.request.get(`/api/templates/${slug}`)).status()).toBe(404);
});

test("templates: lawyer copies and reviews, admin publishes to the catalog", async ({ browser }) => {
  test.setTimeout(240_000); // two catalog cache waits on a production build
  const lawyer = await staff(browser, `e2e-lawyer-${stamp}@example.test`, "lawyer");
  await lawyer.getByRole("link", { name: "Админка" }).click();
  // The first visit after a dev server restart compiles the admin pages.
  await expect(lawyer).toHaveURL(/\/admin\/templates$/, { timeout: 30_000 });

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

  // The catalog is a cached page (revalidate = 60): a production build shows
  // the change within about a minute, next dev at once.
  const card = admin.locator(`a[href="/c/${copySlug}"]`);
  await expect(async () => {
    await admin.goto("/catalog");
    await expect(card.first()).toBeVisible({ timeout: 2_000 });
  }).toPass({ timeout: 75_000, intervals: [3_000] });

  // Clean up: unpublish, the catalog no longer shows it.
  await admin.goto(`/admin/templates/${copySlug}`);
  await admin.getByRole("button", { name: "Снять с публикации" }).click();
  await admin.getByRole("dialog").getByRole("button", { name: "Снять" }).click();
  await expect(admin.getByText("Шаблон снят с публикации")).toBeVisible();
  await expect(async () => {
    await admin.goto("/catalog");
    await expect(card).toHaveCount(0, { timeout: 2_000 });
  }).toPass({ timeout: 75_000, intervals: [3_000] });
});
