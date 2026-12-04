import { expect, signUp, test } from "./fixtures";
import { taskExamples } from "../src/lib/aiSection";

const articlesOff = ["0", "false"].includes((process.env.NEXT_PUBLIC_ARTICLES ?? "").trim().toLowerCase());

test("home: sections in the header, the main action and three entries on the first screen", async ({ page }) => {
  await page.goto("/");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(1440);
  const menu = page.getByRole("navigation", { name: "Главное меню" });
  for (const label of ["Составить документ", "Проверка документов", "ИИ-помощник", "Тарифы"]) {
    await expect(menu.getByRole("link", { name: label })).toBeVisible();
  }
  // Footer (client's edits of 02.12): the requisites table and the site's
  // documents, no duplicate navigation; no contacts until they are set.
  const footer = page.getByRole("contentinfo");
  await expect(footer.getByRole("heading", { name: "Юридическая информация" })).toBeVisible();
  await expect(footer.getByRole("rowheader", { name: "ИНН" })).toBeVisible();
  await expect(footer.getByRole("link", { name: "Политика обработки персональных данных" })).toHaveAttribute("href", "/legal/privacy");
  await expect(footer.getByRole("link", { name: "Калькулятор" })).toHaveCount(0);
  await expect(footer.getByRole("link", { name: "Статьи", exact: true })).toHaveCount(0);
  // Articles stay (client, 03.12): under «Ещё» in the header menu.
  const nav = page.getByRole("navigation", { name: "Главное меню" });
  if (!articlesOff) {
    await nav.getByRole("button", { name: "Ещё" }).click();
    await expect(nav.getByRole("link", { name: "Статьи", exact: true })).toHaveAttribute("href", "/articles");
    await page.keyboard.press("Escape");
  }

  // The story field and all three entries fit above the fold on 1440x900.
  for (const id of ["hero-ask", "entry-templates", "entry-check", "entry-calc"]) {
    const box = await page.getByTestId(id).boundingBox();
    expect(box && box.y + box.height).toBeLessThanOrEqual(900);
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

test("home: a question from the first screen is answered in the AI section", async ({ page }) => {
  // A fresh account has its own daily quota (guest quota is shared per IP in e2e runs).
  await page.goto("/register");
  await signUp(page, `e2e-home-${Date.now()}@example.test`, "e2e-home-password");
  await expect(page).toHaveURL(/\/account/);

  let chatRequests = 0;
  const urls: string[] = [];
  page.on("request", (r) => {
    urls.push(decodeURIComponent(r.url()));
    if (r.url().includes("/api/ai/chat")) chatRequests++;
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
  expect(chatRequests).toBe(1);
  // The story never travels in an address (it may hold names and sums).
  expect(urls.filter((u) => u.includes("квартиру"))).toEqual([]);
  // Going away and back does not resend it either (the Next router state is updated too).
  await page.getByRole("banner").getByRole("link", { name: "Составить документ" }).click();
  await expect(page).toHaveURL(/\/catalog/);
  await page.goBack();
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Помощь с документом");
  await page.waitForTimeout(1000);
  expect(chatRequests).toBe(1);

  // A repeated ?q= does not break the page.
  await page.goto("/ai?q=%D0%BE%D1%82%D0%BF%D1%83%D1%81%D0%BA&q=second");
  await expect(page.getByRole("heading", { level: 1 })).toHaveText("Помощь с документом");
});

test("home: the live sheet fits a phone screen even with long values", async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto("/");
  const sheet = page.getByTestId("live-sheet");
  await sheet.getByLabel("Должность").fill("ведущего специалиста по информационной безопасности");
  await sheet.getByLabel("Работодатель").fill("ООО«ОченьДлинноеНазваниеБезПробеловДляПроверки»");
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(360);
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

// The fullest header (signed in, lawyer, articles and contacts on) fits the
// narrowest desktop width that shows the whole menu.
test("header: the full menu fits 1280px when signed in", async ({ page }) => {
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/register");
  await signUp(page, `e2e-header-${Date.now()}@example.test`, "e2e-header-password");
  await page.goto("/");
  const nav = page.getByRole("navigation", { name: "Главное меню" });
  await expect(nav).toBeVisible();
  await expect(page.getByRole("banner").getByRole("link", { name: /Кабинет/ })).toBeVisible();
  // The lawyer may not be set on this machine: add the items as the header would.
  await nav.evaluate((n) => {
    const links = [...n.querySelectorAll("a")];
    const after = links[1];
    for (const label of ["Помощь юриста", "Судебные документы"]) {
      if (links.some((a) => a.textContent === label)) continue;
      const a = after.cloneNode(true) as HTMLAnchorElement;
      a.textContent = label;
      after.after(a);
    }
  });
  await expect(nav.getByRole("link")).toHaveCount(6);
  await expect(nav.getByRole("button", { name: "Ещё" })).toBeVisible();
  // The row is centred and capped, so wide screens must fit too. A child that
  // spills into the row's padding leaves scrollWidth unchanged: compare edges.
  for (const width of [1280, 1536, 1920]) {
    await page.setViewportSize({ width, height: 800 });
    const spill = await page.evaluate(async () => {
      await document.fonts.ready;
      const row = document.querySelector("header > div") as HTMLElement;
      const box = row.getBoundingClientRect();
      const edge = box.right - parseFloat(getComputedStyle(row).paddingRight);
      const last = (row.lastElementChild as HTMLElement).getBoundingClientRect().right;
      return { spill: last - edge, page: document.documentElement.scrollWidth - innerWidth };
    });
    expect(spill.spill, `header row at ${width}px`).toBeLessThanOrEqual(0);
    expect(spill.page, `page at ${width}px`).toBeLessThanOrEqual(0);
  }
});

// The calculator, articles and contacts live under «Ещё»: it opens on click and closes by
// Escape, a click outside and on going to a page.
test("header: «Ещё» opens and closes", async ({ page }) => {
  test.skip(articlesOff, "articles are turned off");
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  const nav = page.getByRole("navigation", { name: "Главное меню" });
  const more = nav.getByRole("button", { name: "Ещё" });
  await expect(nav.getByRole("link", { name: "Статьи" })).toHaveCount(0);
  await more.click();
  await expect(more).toHaveAttribute("aria-expanded", "true");
  await expect(nav.getByRole("link", { name: "Статьи" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(nav.getByRole("link", { name: "Статьи" })).toHaveCount(0);
  await expect(more).toBeFocused();
  await more.click();
  await page.getByRole("heading", { level: 1 }).click();
  await expect(nav.getByRole("link", { name: "Статьи" })).toHaveCount(0);
  await more.click();
  await nav.getByRole("link", { name: "Статьи" }).click();
  await expect(page).toHaveURL(/\/articles$/);
  await expect(nav.getByRole("link", { name: "Статьи" })).toHaveCount(0);
  await expect(more).toHaveAttribute("data-active", "true");
});

// The final call to action: white text on the coral in the light theme and
// the rosette of the first screen at both sides (owner, 05.12).
test("home: the final block has white text and two rosettes", async ({ page }) => {
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/");
  const cta = page.getByTestId("final-cta");
  await expect(cta.getByTestId("cta-rosette")).toHaveCount(2);
  const link = cta.getByRole("link", { name: "Выбрать документ" });
  await expect(cta.getByRole("heading", { level: 2 })).toHaveCSS("color", "rgb(255, 255, 255)");
  await expect(link).toBeVisible();
  // The button is the other way round there: white with black text.
  await expect(link).toHaveCSS("background-color", "rgb(255, 255, 255)");
  await expect(link).toHaveCSS("color", "rgb(20, 21, 26)");
});

// Keyboard: Tab moves through the menu and closes it once focus leaves it.
test("header: «Ещё» closes when Tab leaves it", async ({ page }) => {
  test.skip(articlesOff, "articles are turned off");
  await page.setViewportSize({ width: 1280, height: 800 });
  await page.goto("/");
  const nav = page.getByRole("navigation", { name: "Главное меню" });
  const more = nav.getByRole("button", { name: "Ещё" });
  await more.click();
  const menuId = await more.getAttribute("aria-controls");
  expect(menuId).toBeTruthy();
  const menu = page.locator(`[id="${menuId}"]`);
  await expect(menu).toBeVisible();
  const count = await menu.getByRole("link").count();
  for (let i = 0; i < count; i++) {
    await page.keyboard.press("Tab");
    await expect(menu).toBeVisible();
    await expect(menu.getByRole("link").nth(i)).toBeFocused();
  }
  await page.keyboard.press("Tab");
  await expect(menu).toHaveCount(0);
  await expect(more).toHaveAttribute("aria-expanded", "false");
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
    const menu = page.getByRole("navigation", { name: "Мобильное меню" });
    await toggle.click();
    await expect(menu).toBeVisible();
    await page.keyboard.press("Escape");
    await expect(menu).toHaveCount(0);
    await expect(toggle).toBeFocused();
    await toggle.click();
    await expect(menu).toBeVisible();
    await page.mouse.click(200, 700);
    await expect(menu).toHaveCount(0);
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
