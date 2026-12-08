import { expect, test } from "./fixtures";

test("guest sees counter and protected pages redirect to login", async ({ page }) => {
  await page.goto("/ai");
  // The guest limit the server uses (e2e-build raises it: the per-IP counter is shared by every run of the day).
  const limits = await (await page.request.get("/api/ai/limits")).json();
  await expect(page.getByTestId("ai-quota")).toContainText(`из ${limits.guest} бесплатных вопросов`);
  await page.goto("/account");
  await expect(page).toHaveURL(/\/login\?next=%2Faccount/);
  await page.goto("/c/no-such-template");
  await expect(page.getByText("404")).toBeVisible();
});
