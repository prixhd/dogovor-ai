import { expect, openMenu, signUpApi, test } from "./fixtures";
import { taskExamples } from "../src/lib/aiSection";

const articlesOff = ["0", "false"].includes((process.env.NEXT_PUBLIC_ARTICLES ?? "").trim().toLowerCase());

test("home: sections in the header, the main action and three entries on the first screen", { tag: "@smoke" }, async ({ page }) => {
  await page.goto("/");
  const viewport = page.viewportSize();
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(viewport?.width ?? 1440);
  const menu = await openMenu(page);
  for (const label of ["Составить документ", "Проверка документов", "ИИ-помощник", "Тарифы"]) {
    await expect(menu.getByRole("link", { name: label })).toBeVisible();
  }
  // Articles stay (client, 03.12): in the header menu.
  if (!articlesOff) await expect(menu.getByRole("link", { name: "Статьи", exact: true })).toHaveAttribute("href", "/articles");
  await page.keyboard.press("Escape");
  // Footer (client's edits of 02.12): the requisites table and the site's
  // documents, no duplicate navigation; no contacts until they are set.
  const footer = page.getByRole("contentinfo");
  await expect(footer.getByRole("heading", { name: "Юридическая информация" })).toBeVisible();
  await expect(footer.getByRole("rowheader", { name: "ИНН" })).toBeVisible();
  await expect(footer.getByRole("link", { name: "Политика обработки персональных данных" })).toHaveAttribute("href", "/legal/privacy");
  await expect(footer.getByRole("link", { name: "Калькулятор" })).toHaveCount(0);
  await expect(footer.getByRole("link", { name: "Статьи", exact: true })).toHaveCount(0);

  // The story field and all three entries fit above the fold on 1440x900.
  for (const id of ["hero-ask", "entry-templates", "entry-check", "entry-calc"]) {
    const box = await page.getByTestId(id).boundingBox();
    if (viewport && viewport.width >= 1280) expect(box && box.y + box.height).toBeLessThanOrEqual(900);
    else await expect(page.getByTestId(id)).toBeVisible();
  }
  await expect(page.getByTestId("hero-ask").getByRole("link", { name: /Каталог: \d+ документ/ })).toBeVisible();

  // The live sheet (in «Как это работает»): a field edited in the sheet changes the clause text.
  const sheet = page.getByTestId("live-sheet");
  await sheet.getByLabel("Должность").fill("бухгалтера");
  await expect(sheet.getByLabel("Должность")).toHaveValue("бухгалтера");
  await sheet.getByLabel("Работодатель").fill("ООО «Вектор»");
  await expect(sheet).toContainText("на работу в ООО «Вектор»");
  await sheet.getByRole("combobox").selectOption("0");
  await expect(sheet).toContainText("Испытание при приёме на работу не устанавливается.");
  await sheet.getByRole("combobox").selectOption("2");
  await expect(sheet).toContainText("испытание сроком 2 месяца (ст. 70 ТК РФ)");

  // Entries lead to their sections.
  for (const [id, url] of [["entry-templates", /\/catalog$/], ["entry-calc", /\/calculator$/], ["entry-check", /\/check$/]] as const) {
    await page.goto("/");
    await page.getByTestId(id).click();
    await expect(page).toHaveURL(url);
  }
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Проверьте документ до подписания");
});

test("home: a question from the first screen is answered in the AI section", { tag: "@smoke" }, async ({ page }) => {
  // A fresh account has its own daily quota (guest quota is shared per IP in e2e runs).
  await signUpApi(page, `e2e-home-${Date.now()}@example.test`, "e2e-home-password");

  let previewRequests = 0;
  let generationRequests = 0;
  const urls: string[] = [];
  page.on("request", (r) => {
    urls.push(decodeURIComponent(r.url()));
    if (new URL(r.url()).pathname === "/api/ai/chat" && r.method() === "POST") {
      const body = r.postDataJSON();
      if (body.privacyPreview === true) previewRequests++;
      else if (!body.privacyPreview && body.privacyReview?.confirmed === true) generationRequests++;
    }
  });
  await page.goto("/");
  await page.getByLabel("Расскажите, что случилось").fill(taskExamples[0]);
  await page.getByRole("button", { name: "Подобрать документ" }).click();
  // A public → private click loads a new page (strict CSP): wait for the AI
  // section first, then for the suggested document.
  await expect(page).toHaveURL(/\/ai/);
  await expect(page.getByRole("heading", { level: 1 })).not.toContainText("Конструктор юридических документов");
  await expect(page.getByTestId("ai-suggest")).toContainText("Договор найма квартиры", { timeout: 20_000 });
  await expect(page.getByText(taskExamples[0], { exact: true })).toHaveCount(1);
  // The question is dropped from the URL, so a reload does not ask again; a
  // signed-in user gets the saved dialog id instead (?c=), which reopens it.
  await expect(page).toHaveURL(/\/ai(\?c=[0-9a-f-]{36})?$/);
  expect(previewRequests).toBe(1);
  expect(generationRequests).toBe(1);
  // The story never travels in an address (it may hold names and sums).
  expect(urls.filter((u) => u.includes("квартиру"))).toEqual([]);
  // Going away and back does not resend it either (the Next router state is updated too).
  await (await openMenu(page)).getByRole("link", { name: "Составить документ" }).click();
  await expect(page).toHaveURL(/\/catalog/);
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("ИИ-помощник");
  await page.waitForTimeout(1000);
  expect(previewRequests).toBe(1);
  expect(generationRequests).toBe(1);

  // A repeated ?q= does not break the page.
  await page.goto("/ai?q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA&q=second");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("ИИ-помощник");
});

test("home: the live sheet fits a phone screen even with long values", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/");
  const sheet = page.getByTestId("live-sheet");
  await sheet.getByLabel("Должность").fill("ведущего специалиста по информационной безопасности");
  await sheet.getByLabel("Работодатель").fill("ООО«ОченьДлинноеНазваниеБезПробеловДляПроверки»");
  await expect.poll(() => page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
});

test("articles are on, contacts stay hidden until set", async ({ page }) => {
  test.skip(articlesOff, "articles are turned off");
  expect((await page.goto("/articles"))?.status()).toBe(200);
  await expect(page.getByRole("heading", { level: 1, name: "Статьи" })).toBeVisible();
  const sitemap = await (await page.request.get("/sitemap.xml")).text();
  expect(sitemap).toContain("/articles");
  // The server's own environment decides (make dev reads .env), not this process's.
  const contactsSet = (await page.request.get("/contacts")).status() === 200;
  test.skip(contactsSet, "contacts are set on this machine");
  expect((await page.goto("/contacts"))?.status()).toBe(404);
  expect(sitemap).not.toContain("/contacts");
});

// Owner, 05.12 (until the client approves a header): every section sits
// behind the hamburger at all widths; the row keeps the logo, the theme and
// the sign-in. The menu closes by Escape, a click outside and Tab leaving it.
test("header: the sections are behind the hamburger on a wide screen too", async ({ page }) => {
  await page.setViewportSize({ width: 1920, height: 900 });
  await page.goto("/");
  const banner = page.getByRole("banner");
  await expect(banner.getByRole("link", { name: "Составить документ" })).toHaveCount(0);
  await expect(banner.getByRole("link", { name: "Войти" })).toBeVisible();
  const toggle = banner.getByRole("button", { name: "Меню" });
  await toggle.click();
  const menu = page.getByRole("navigation", { name: "Главное меню" });
  for (const label of ["Составить документ", "Проверка документов", "ИИ-помощник", "Тарифы", "Калькулятор"]) {
    await expect(menu.getByRole("link", { name: label })).toBeVisible();
  }
  // A card under the button, not a full-width sheet.
  const box = (await menu.boundingBox())!;
  expect(box.width).toBeLessThan(500);
  await page.keyboard.press("Escape");
  await expect(menu).toHaveCount(0);
  await expect(toggle).toBeFocused();
  await toggle.click();
  await page.getByRole("heading", { level: 1 }).click();
  await expect(menu).toHaveCount(0);
  // Keyboard: Tab through every link, then out of the menu closes it.
  await toggle.click();
  const count = await menu.getByRole("link").count();
  for (let i = 0; i < count; i++) {
    await page.keyboard.press("Tab");
    await expect(menu.getByRole("link").nth(i)).toBeFocused();
  }
  await page.keyboard.press("Tab");
  await expect(menu).toHaveCount(0);
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  // A link goes to its page and the menu closes.
  await toggle.click();
  await menu.getByRole("link", { name: "Тарифы" }).click();
  await expect(page).toHaveURL(/\/tariffs$/);
  await expect(menu).toHaveCount(0);
});

// The final call to action: white text on the coral in the light theme and
// the rosette of the first screen at both sides (owner, 05.12).
test("home: the final block has white text and two rosettes", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  const cta = page.getByTestId("final-cta");
  await expect(cta.getByTestId("cta-rosette")).toHaveCount(2);
  await expect(cta.getByTestId("cta-rosette").first()).toBeVisible();
  // Below 768 px the two rosettes would overlap, so they go (owner, 09.12).
  await page.setViewportSize({ width: 375, height: 812 });
  await expect(cta.getByTestId("cta-rosette").first()).toBeHidden();
  await expect(cta.getByTestId("cta-rosette").last()).toBeHidden();
  await page.setViewportSize({ width: 1280, height: 800 });
  const link = cta.getByRole("link", { name: "Выбрать документ" });
  await expect(cta.getByRole("heading", { level: 2 })).toHaveCSS("color", "rgb(255, 255, 255)");
  await expect(link).toBeVisible();
  // The button is the other way round there: white with black text.
  await expect(link).toHaveCSS("background-color", "rgb(255, 255, 255)");
  await expect(link).toHaveCSS("color", "rgb(20, 21, 26)");
});

// Body text is set in the brand font (Inter), headings in Manrope, the
// document sheet in PT Serif. Guards the theme variables actually reaching
// plain CSS: a bare var(--font-sans) once fell back to the system font.
test("fonts: body in Inter, headings in Manrope, the sheet in PT Serif", async ({ page }) => {
  await page.goto("/");
  await page.evaluate(() => document.fonts.ready);
  const fonts = await page.evaluate(() => {
    const family = (el: Element | null) => (el ? getComputedStyle(el).fontFamily : "");
    return {
      body: family(document.body),
      heading: family(document.querySelector("h1")),
      sheet: family(document.querySelector(".doc-sheet")),
      interLoaded: document.fonts.check("14px Inter"),
    };
  });
  // next/font names the family "Inter" (fallback: "Inter Fallback").
  expect(fonts.body).toMatch(/^"?Inter"?,/);
  expect(fonts.heading).toMatch(/^"?Manrope"?,/);
  expect(fonts.sheet).toMatch(/^"?PT Serif"?,/);
  expect(fonts.interLoaded).toBe(true);
});

// The guilloché rosettes are one cached SVG painted through a CSS mask, not
// ~170 KB of inline SVG each in the page and its RSC payload.
test("home: the rosettes don't weigh down the page", async ({ request }) => {
  const html = await (await request.get("/")).text();
  expect(html.length).toBeLessThan(500_000);
  const svg = await request.get("/guilloche.svg");
  expect(svg.status()).toBe(200);
  expect(svg.headers()["content-type"]).toBe("image/svg+xml");
});

// Phones: the menu closes by Escape and by a tap outside it, and only the
// site header stays pinned (section headers scroll away).
test("mobile: the menu closes by Escape or a tap outside; section headers don't pin", async ({ browser }) => {
  const ctx = await browser.newContext({ viewport: { width: 390, height: 780 }, hasTouch: true });
  const page = await ctx.newPage();
  try {
    await page.goto("/");
    const toggle = page.getByRole("button", { name: "Меню" });
    const menu = page.getByRole("navigation", { name: "Главное меню" });
    await toggle.click();
    await expect(menu).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);
    await expect(toggle).toBeFocused();
    await toggle.click();
    await expect(menu).toBeVisible();
    // A tap on the empty page margin: the old point (200, 700) landed on an
    // entry card, a link since the feature cards (08.12), and a production
    // build followed it at once.
    await page.mouse.click(4, 650);
    await expect(menu).toHaveCount(0);
    await expect(page).toHaveURL(/\/$/);
    const pos = await page.locator(".topic-head").first().evaluate((el) => getComputedStyle(el).position);
    expect(pos).toBe("static");
  } finally {
    await ctx.close();
  }
});

// First visit follows the device's light/dark setting; a theme the person
// picked with the toggle wins over it.
test("theme: follows the system until the person picks one", async ({ browser }) => {
  const ctx = await browser.newContext({ colorScheme: "dark" });
  const page = await ctx.newPage();
  try {
    await page.goto("/");
    await expect(page.locator("html")).toHaveAttribute("data-theme", "dark");
    await page.getByRole("button", { name: "Светлая тема" }).click();
    await page.reload();
    await expect(page.locator("html")).toHaveAttribute("data-theme", "light");
  } finally {
    await ctx.close();
  }
});

// Client's answers of 04.12: his own title and subtitle; no "5 minutes"
// promise anywhere (documents are not made in five minutes).
test("home: title and subtitle from the owner", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Конструктор юридических документов");
  await expect(page.getByText("Объясните ИИ, какую задачу хотите решить. ИИ поможет выбрать шаблон и составит необходимый вам документ.")).toBeVisible();
  await expect(page).toHaveTitle("договор.ai: конструктор юридических документов");
  for (const path of ["/", "/ui"]) {
    await page.goto(path);
    await expect(page.locator("body")).not.toContainText("5 минут");
  }
});

// Client, 04.12: no questions about norms on the site — no copy offers them.
test("site copy does not offer answers about norms", async ({ page }) => {
  await page.goto("/");
  await expect(page.getByText("Откуда ИИ берёт ссылки на статьи?")).toHaveCount(0);
  await page.goto("/ai");
  await expect(page.locator("body")).not.toContainText("объяснит, на какие статьи");
  await expect(page.locator('meta[name="description"]')).not.toHaveAttribute("content", /объяснит, на какие статьи/);
  await page.goto("/legal/terms");
  await expect(page.locator("body")).not.toContainText("правок и вопросов");
});

// Owner, 08.12: scrolled under the pinned «Как это работает» heading, the
// step icon showed through it and covered the word. The heading must stay on top.
test("a pinned section heading covers the cards scrolled under it", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  const top = await page.evaluate(async () => {
    const icon = document.querySelector<HTMLElement>("#how [data-slot=feature-icon]")!;
    window.scrollBy({ top: icon.getBoundingClientRect().top - 110, behavior: "instant" });
    // An instant scroll: two frames are enough for the sticky layout.
    await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    const r = icon.getBoundingClientRect();
    return document.elementFromPoint(r.left + r.width / 2, r.top + 6)?.closest(".topic-head") ? "head" : "card";
  });
  expect(top).toBe("head");
});
