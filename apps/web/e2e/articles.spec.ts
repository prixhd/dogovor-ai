import { execFileSync } from "node:child_process";
import path from "node:path";
import { enrollMfa, expect, hydrated, signUp, test } from "./fixtures";

const image = path.resolve(__dirname, "fixtures/cover.png");

// The articles section is on (the client kept it, 03.12) unless turned off.
test.skip(["0", "false"].includes((process.env.NEXT_PUBLIC_ARTICLES ?? "").trim().toLowerCase()), "articles are turned off");

test("articles: editor writes, publishes, the site and sitemap show it", async ({ page }) => {
  test.slow(); // waits up to a minute for the cached article page to expire
  const stamp = Date.now();
  const email = `e2e-editor-${stamp}@example.test`;
  await page.goto("/register");
  await signUp(page, email, "e2e-editor-password");
  await expect(page).toHaveURL(/\/account/);
  execFileSync("go", ["run", "./cmd/admin", "-email", email, "-role", "editor"], { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" });
  await enrollMfa(page);

  const slug = `e2e-dogovor-arendy-${stamp}`;
  const tag = `e2e${stamp}`;
  let id = "";
  try {
    await page.goto("/admin/articles");
    await page.getByRole("button", { name: "Создать" }).click();
    await page.getByLabel("Заголовок").fill("Как составить договор аренды");
    await page.getByLabel("Адрес страницы").fill(slug);
    await page.getByRole("dialog").getByRole("button", { name: "Создать" }).click();
    await expect(page).toHaveURL(/\/admin\/articles\/[0-9a-f-]{36}$/);
    id = page.url().split("/").pop()!;

    // Text with two sections and an uploaded picture via the toolbar.
    const body = page.getByLabel("Текст статьи");
    await body.fill("Вступление о договоре аренды.\n\n## Что указать в договоре\n\nАдрес и срок.\n\n## Как подписать\n\nВ двух экземплярах.\n\n");
    await body.press("End");
    await page.getByLabel("Загрузить картинку в текст").setInputFiles(image);
    await expect(body).toHaveValue(/!\[описание\]\(\/api\/uploads\/[a-f0-9]{32}\.png\)/);
    await page.getByLabel("Теги через запятую").fill(tag);
    await page.getByRole("group", { name: "Связанные шаблоны" }).getByLabel(/квартиры/).check();
    await page.getByRole("tab", { name: "Предпросмотр" }).click();
    await expect(page.getByTestId("article-preview").locator("h2")).toHaveCount(2);
    await page.getByRole("button", { name: "Опубликовать" }).click();
    await expect(page.getByText("Опубликована").first()).toBeVisible();

    // The site: list, tag, search, the article page.
    await page.goto(`/articles?tag=${tag}`);
    await expect(page.getByRole("link", { name: /Как составить договор аренды/ })).toBeVisible();
    await page.goto(`/articles?q=${encodeURIComponent("составить договор аренды")}`);
    await page.getByRole("link", { name: /Как составить договор аренды/ }).first().click();
    await expect(page).toHaveURL(new RegExp(`/articles/${slug}$`));
    await hydrated(page); // a client-side navigation: wait until the page is live
    await expect(page.getByRole("heading", { level: 1 })).toHaveText("Как составить договор аренды");
    await expect(page.getByRole("navigation", { name: "Содержание" })).toContainText("Что указать в договоре");
    const img = page.locator(".article-body img");
    await expect(img).toHaveCount(1);
    expect(await img.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0)).toBe(true);
    await page.getByTestId("article-templates").getByRole("link", { name: /квартиры/ }).click();
    await expect(page).toHaveURL(/\/c\/arenda-zhilya/, { timeout: 30_000 }); // the constructor compiles on first visit in dev

    // Sitemap, then unpublishing hides the page.
    const sitemap = await (await page.request.get("/sitemap.xml")).text();
    expect(sitemap).toContain(`/articles/${slug}`);
    await page.goto(`/admin/articles/${id}`);
    await page.getByRole("button", { name: "Снять с публикации" }).click();
    await expect(page.getByText("Черновик").first()).toBeVisible();
    // The article page is cached for 60 s (public page cache): it disappears
    // within a minute, not at once.
    await expect.poll(async () => (await page.request.get(`/articles/${slug}`)).status(), { timeout: 80_000, intervals: [5_000] }).toBe(404);
  } finally {
    if (id) {
      const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
      await page.request.delete(`/api/admin/articles/${id}`, { headers: { "X-CSRF-Token": csrf } });
    }
  }
});
