import { expect, signUp, test, type Page } from "./fixtures";

async function csrf(page: Page) {
  return (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
}

// Website documents (client's edits, п. 4): the category, the pack block and
// an offer filled from a sole trader's card.
test("catalog: site documents — the category, the pack and an offer from a card", async ({ page }) => {
  await page.goto("/catalog");
  const plaque = page.getByTestId("site-pack");
  await expect(plaque).toContainText("Набор для сайта");
  await plaque.getByRole("button", { name: "Открыть набор" }).click();
  await expect(page).toHaveURL(/\/catalog\?cat=sites$/);
  await expect(page.getByRole("group", { name: "Категории" }).getByRole("button", { name: /Для сайтов/ })).toHaveAttribute("aria-pressed", "true");

  // The full block lists the pack in filling order and says they are drafts.
  const pack = page.getByRole("region", { name: "Набор для сайта" });
  await expect(pack.getByText("Черновики")).toBeVisible();
  const links = pack.getByRole("link");
  await expect(links).toHaveCount(2);
  await expect(links.nth(0)).toHaveAttribute("href", "/c/oferta-uslugi");
  await expect(links.nth(1)).toHaveAttribute("href", "/c/polzovatelskoe-soglashenie");

  // A sole trader's card fills the offer's details.
  await page.goto("/register");
  await signUp(page, `e2e-sites-${Date.now()}@example.test`, "e2e-sites-password");
  await expect(page).toHaveURL(/\/account/);
  const r = await page.request.post("/api/parties", {
    data: { kind: "ip", title: "", data: { name: "Петрова Анна Сергеевна", inn: "500100732259", ogrn: "304500116000157", email: "hello@risuem-vmeste.ru" } },
    headers: { "X-CSRF-Token": await csrf(page) },
  });
  expect(r.status()).toBe(201);

  await page.goto("/c/oferta-uslugi");
  const sheet = page.getByRole("article", { name: "Предпросмотр документа" });
  await expect(sheet).toContainText("ПУБЛИЧНАЯ ОФЕРТА НА ОКАЗАНИЕ УСЛУГ");
  await page.getByLabel("Адрес сайта").fill("risuem-vmeste.ru");
  await page.getByRole("tab", { name: "По карточке" }).click();
  await page.getByRole("button", { name: "Петрова Анна Сергеевна" }).click();
  await expect(sheet).toContainText("ИНН 500100732259");
  await expect(sheet).toContainText("Почта: hello@risuem-vmeste.ru");
  await expect(sheet).toContainText("Сайт: risuem-vmeste.ru");
  // No signature lines: the offer is accepted by payment.
  await expect(sheet).not.toContainText("_____________ /");
});
