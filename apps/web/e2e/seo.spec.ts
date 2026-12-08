import { expect, test } from "./fixtures";

// Every public page names its own canonical address (CLAUDE.md: title,
// description, canonical on public pages).
for (const path of ["/", "/catalog", "/ai", "/check", "/tariffs", "/calculator", "/c/zaym"]) {
  test(`seo: ${path} has its own canonical and a share image`, async ({ request }) => {
    const html = await (await request.get(path)).text();
    const canonical = html.match(/<link rel="canonical" href="([^"]+)"/)?.[1];
    expect(canonical && new URL(canonical).pathname).toBe(path);
    const image = html.match(/<meta property="og:image" content="([^"]+)"/)?.[1];
    expect(image).toBeTruthy();
    expect(html).toContain('<meta name="twitter:card" content="summary_large_image"/>');
  });
}

test("seo: the share image is a 1200x630 PNG", async ({ request }) => {
  const html = await (await request.get("/")).text();
  const image = html.match(/<meta property="og:image" content="([^"]+)"/)![1];
  const res = await request.get(new URL(image).pathname);
  expect(res.status()).toBe(200);
  expect(res.headers()["content-type"]).toBe("image/png");
  expect(html).toContain('<meta property="og:image:width" content="1200"/>');
  expect(html).toContain('<meta property="og:image:height" content="630"/>');
});

test("seo: the 404 page says so in the tab title", async ({ page }) => {
  const res = await page.goto("/no-such-page");
  expect(res?.status()).toBe(404);
  await expect(page).toHaveTitle(/^Страница не найдена/);
});

const jsonLd = async (html: string) =>
  [...html.matchAll(/<script type="application\/ld\+json"[^>]*>(.*?)<\/script>/g)].map((m) => JSON.parse(m[1]));

test("seo: home describes the site, a template page the trail its toolbar shows", async ({ request }) => {
  const home = await jsonLd(await (await request.get("/")).text());
  const types = home.flatMap((d) => (d["@graph"] ?? [d]).map((n: { "@type": string }) => n["@type"]));
  expect(types).toEqual(expect.arrayContaining(["WebSite", "Organization"]));

  const page = await jsonLd(await (await request.get("/c/zaym")).text());
  const crumbs = page.find((d) => d["@type"] === "BreadcrumbList");
  expect(crumbs.itemListElement.map((i: { name: string }) => i.name)).toEqual(["Каталог документов", expect.stringMatching(/займ/i)]);
});

// A template that does not exist is a real 404, not a 200 page that says so
// (search engines call that a soft 404).
test("seo: an unknown template answers 404", async ({ page }) => {
  const res = await page.goto("/c/no-such-template");
  expect(res?.status()).toBe(404);
  await expect(page).toHaveTitle(/^Страница не найдена/);
  await expect(page.getByRole("heading", { name: "404" })).toBeVisible();
});

// Polish QA 08.12: the catalog's cards were drawn only in the browser (the
// static page held a skeleton), so crawlers found templates via the sitemap only.
test("seo: the catalog HTML links every template without JavaScript", async ({ request }) => {
  const html = await (await request.get("/catalog")).text();
  expect(html).toContain('href="/c/zaym"');
  expect(html.match(/href="\/c\/[a-z0-9-]+"/g)?.length ?? 0).toBeGreaterThanOrEqual(6);
});

test("seo: favicon.ico and the home-screen icon are served", async ({ request }) => {
  for (const [path, type] of [["/favicon.ico", "image/"], ["/apple-icon.png", "image/png"]]) {
    const r = await request.get(path);
    expect(r.status(), path).toBe(200);
    expect(r.headers()["content-type"]).toContain(type);
  }
});

// SEO review 08.12: the template page holds its description and sections in
// the HTML; the visible FAQ is marked up; llms.txt lists the catalog.
test("seo: a template page describes the document in its HTML", async ({ request }) => {
  const html = await (await request.get("/c/zaym")).text();
  expect(html).toContain("О документе: ");
  expect(html).toContain("Что заполняется в анкете");
});

test("seo: the home FAQ is marked up as FAQPage with the visible questions", async ({ page }) => {
  await page.goto("/");
  const ld = await page.locator('script[type="application/ld+json"]').allTextContents();
  const faq = ld.map((s) => JSON.parse(s)).find((j) => j["@type"] === "FAQPage");
  expect(faq?.mainEntity.length).toBeGreaterThan(0);
  await expect(page.getByText(faq.mainEntity[0].name, { exact: true })).toBeVisible();
});

test("seo: llms.txt names the site and links the templates", async ({ request }) => {
  const r = await request.get("/llms.txt");
  expect(r.headers()["content-type"]).toContain("text/plain");
  const txt = await r.text();
  expect(txt.startsWith("# договор.ai")).toBe(true);
  expect(txt).toMatch(/\]\(https?:\/\/[^)]+\/c\/zaym\)/);
});

// A client that is not a browser (Node's fetch, link previews) sends
// Sec-Fetch-Mode "cors" without Sec-Fetch-Site: it got an empty 204.
test("seo: a non-browser fetch of a private-mode page gets the page", async ({ request }) => {
  const r = await request.get("/c/zaym", { headers: { "sec-fetch-mode": "cors" } });
  expect(r.status()).toBe(200);
  expect(await r.text()).toContain("<h1");
});
