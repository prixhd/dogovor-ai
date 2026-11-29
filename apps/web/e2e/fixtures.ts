import { test as base, type Browser, type BrowserContextOptions, type Page } from "@playwright/test";

export { expect } from "@playwright/test";
export type { Browser, Page } from "@playwright/test";

/**
 * Waits until React has hydrated every interactive element on the page. Next
 * hydrates route segments separately, so a root-level flag is not enough:
 * filling a form before its segment hydrates loses the typed values. React
 * attaches a `__reactProps$…` key to each DOM node it has hydrated.
 */
export async function hydrated(page: Page) {
  await page.waitForFunction(
    () =>
      [...document.querySelectorAll("button, input, textarea, select, form")].every((el) =>
        Object.keys(el).some((k) => k.startsWith("__reactProps")),
      ),
    undefined,
    { timeout: 30_000 },
  );
}

/** Makes page.goto and page.reload wait for hydration, not just the load event. */
export function readyPage(page: Page): Page {
  const goto = page.goto.bind(page);
  const reload = page.reload.bind(page);
  page.goto = async (...args) => {
    const res = await goto(...args);
    await hydrated(page);
    return res;
  };
  page.reload = async (...args) => {
    const res = await reload(...args);
    await hydrated(page);
    return res;
  };
  return page;
}

/** A page in a fresh browser context with the same hydration waits. */
export async function newReadyPage(browser: Browser, options?: BrowserContextOptions): Promise<Page> {
  return readyPage(await (await browser.newContext(options)).newPage());
}

export const test = base.extend({
  // Named `provide`, not `use`: the React hooks lint rule treats `use(...)` as a hook.
  page: async ({ page }, provide) => {
    await provide(readyPage(page));
  },
});
