import { expect, newReadyPage, test } from "./fixtures";
import type { BrowserContext } from "@playwright/test";

// Tests intentionally share a worker so later tests observe fixture teardown.
test.describe("helper context lifecycle", () => {
  test.describe.configure({ mode: "serial" });
  let previous: BrowserContext;
  let callerOwned: BrowserContext;

  test("creates helper pages owned by this test", async ({ browser }) => {
    callerOwned = await browser.newContext();
    const page = await newReadyPage(browser);
    previous = page.context();
    await page.setContent("<p>First helper</p>");
    await expect(page.getByText("First helper")).toBeVisible();
    await newReadyPage(browser);
  });

  test("does not keep helper contexts from the previous test", async ({ browser }) => {
    expect(browser.contexts()).not.toContain(previous);
    expect(previous.pages()).toHaveLength(0);
    expect(browser.contexts()).toContain(callerOwned);
    await callerOwned.close();
  });

  test("creates helper pages before an expected test-body failure", async ({ browser }) => {
    callerOwned = await browser.newContext();
    const page = await newReadyPage(browser);
    previous = page.context();
    test.fail();
    throw new Error("Intentional body failure to exercise helper cleanup");
  });

  test("cleans helper contexts even when the previous body failed", async ({ browser }) => {
    expect(browser.contexts()).not.toContain(previous);
    expect(previous.pages()).toHaveLength(0);
    expect(browser.contexts()).toContain(callerOwned);
    await callerOwned.close();
  });
});
