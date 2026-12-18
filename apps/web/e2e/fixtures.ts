import { execFileSync } from "node:child_process";
import { existsSync } from "node:fs";
import os from "node:os";
import path from "node:path";
import { createHmac } from "node:crypto";
import { test as base, type Browser, type BrowserContext, type BrowserContextOptions, type Page } from "@playwright/test";

import { expect } from "@playwright/test";
export { expect };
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
  const context = await browser.newContext(options);
  helperContexts?.push(context);
  const page = await context.newPage();
  guarded?.push(watchCsp(page));
  await skipCookieNotice(page);
  if (approvePrivacyAutomatically) await installPrivacyApproval(page);
  return readyPage(page);
}

// Violation lists of the running test's pages (set by the cspGuard fixture).
let guarded: string[][] | null = null;
// Contexts opened by newReadyPage belong to the running test, not the worker.
let helperContexts: BrowserContext[] | null = null;
let approvePrivacyAutomatically = true;

async function installPrivacyApproval(page: Page) {
  const dialog = page.getByRole("dialog", { name: "Проверьте данные перед отправкой" });
  await page.addLocatorHandler(dialog, async () => {
    await dialog.getByRole("button", { name: /^(Отправить подготовленный текст|Заполнить локально)$/ }).click();
  });
}

/** Test setup clients explicitly prepare and confirm instead of bypassing review. */
export async function confirmedAIRequest(page: Page, path: string, data: Record<string, unknown>) {
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const headers = { "X-CSRF-Token": csrf };
  const preview = await page.request.post(path, { data: { ...data, privacyPreview: true }, headers });
  if (!preview.ok()) return preview;
  const prepared = await preview.json() as { privacyPreview: boolean; parts: unknown[] };
  expect(prepared.privacyPreview).toBe(true);
  return page.request.post(path, { data: { ...data, privacyReview: { confirmed: true, parts: prepared.parts } }, headers });
}

export const test = base.extend<{ cspGuard: string[][]; page: Page; autoPrivacyReview: boolean }>({
  autoPrivacyReview: [true, { option: true }],
  // Every test fails on a Content Security Policy violation in any of its
  // pages. The guard owns the lists; `page` depends on it, so the guard is
  // set up first and checks after the pages are closed.
  cspGuard: [
    async ({ autoPrivacyReview }, provide) => {
      approvePrivacyAutomatically = autoPrivacyReview;
      const lists: string[][] = [];
      const contexts: BrowserContext[] = [];
      guarded = lists;
      helperContexts = contexts;
      try {
        await provide(lists);
      } finally {
        guarded = null;
        helperContexts = null;
        // Close only our helpers, including when a test/setup/CSP check fails.
        // Closing the pages first also lets the CSP guard collect final events.
        await Promise.all(contexts.map((context) => context.close()));
      }
      expect(lists.flat(), "CSP violations").toEqual([]);
    },
    { auto: true },
  ],
  // Named `provide`, not `use`: the React hooks lint rule treats `use(...)` as a hook.
  page: async ({ page, cspGuard, autoPrivacyReview }, provide) => {
    cspGuard.push(watchCsp(page));
    await skipCookieNotice(page);
    if (autoPrivacyReview) await installPrivacyApproval(page);
    await provide(readyPage(page));
  },
});

/** Collects CSP violations reported in the page's console. */
export function watchCsp(page: Page): string[] {
  const seen: string[] = [];
  page.on("console", (m) => {
    if (/Content Security Policy/i.test(m.text())) seen.push(m.text());
  });
  return seen;
}

const B32 = "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567";

/** RFC 6238 code (SHA-1, 30 s, 6 digits) for a base32 secret; `step` shifts the time step. */
export function totp(secretB32: string, step = 0): string {
  let bits = "";
  for (const ch of secretB32.replace(/=+$/, "").toUpperCase()) bits += B32.indexOf(ch).toString(2).padStart(5, "0");
  const key = Buffer.from(bits.match(/.{8}/g)!.map((b) => parseInt(b, 2)));
  const msg = Buffer.alloc(8);
  msg.writeBigUInt64BE(BigInt(Math.floor(Date.now() / 30_000) + step));
  const h = createHmac("sha1", key).update(msg).digest();
  const off = h[h.length - 1] & 0x0f;
  return String((h.readUInt32BE(off) & 0x7fffffff) % 1_000_000).padStart(6, "0");
}

/** Enrols the signed-in staff member of this page in 2FA through the API; returns backup codes. */
export async function enrollMfa(page: Page): Promise<string[]> {
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const headers = { "X-CSRF-Token": csrf };
  // Enrolment needs the one-time link from the email (09.12).
  const { user } = await (await page.request.get("/api/auth/me")).json();
  const asked = Date.now();
  const link = await page.request.post("/api/auth/mfa/link", { headers });
  if (link.status() !== 204) throw new Error(`mfa link: ${link.status()} ${await link.text()}`);
  const token = await mailToken(user.email, /двухфакторного/, asked);
  const setup = await page.request.post("/api/auth/mfa/setup", { data: { token }, headers });
  if (setup.status() !== 200) throw new Error(`mfa setup: ${setup.status()} ${await setup.text()}`);
  const { secret } = await setup.json();
  const enable = await page.request.post("/api/auth/mfa/enable", { data: { code: totp(secret), token }, headers });
  if (enable.status() !== 200) throw new Error(`mfa enable: ${enable.status()} ${await enable.text()}`);
  return (await enable.json()).backupCodes;
}

const mailpit = process.env.MAILPIT_URL ?? "http://localhost:8025";

/**
 * The token of the latest link sent to an address (read from Mailpit),
 * only from emails created at or after `since` (ms).
 */
export async function mailToken(to: string, subject: RegExp, since = 0): Promise<string> {
  for (let i = 0; i < 50; i++) {
    const res = await fetch(`${mailpit}/api/v1/search?query=${encodeURIComponent(`to:"${to}"`)}`);
    const { messages = [] } = (await res.json()) as { messages?: { ID: string; Subject: string; Created: string }[] };
    const m = messages
      .filter((x) => subject.test(x.Subject) && Date.parse(x.Created) >= since - 1000)
      .sort((a, b) => Date.parse(b.Created) - Date.parse(a.Created))[0];
    if (m) {
      const full = (await (await fetch(`${mailpit}/api/v1/message/${m.ID}`)).json()) as { Text: string };
      const tok = /token=([A-Za-z0-9_-]+)/.exec(full.Text)?.[1];
      if (tok) return tok;
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error(`no "${subject}" email to ${to} in Mailpit`);
}

/** Confirms the signed-in user's address through the link in the email. */
export async function confirmEmail(page: Page, email: string) {
  const token = await mailToken(email, /Подтвердите/);
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const res = await page.request.post("/api/auth/verify", { data: { token }, headers: { "X-CSRF-Token": csrf } });
  if (res.status() !== 200) throw new Error(`verify: ${res.status()} ${await res.text()}`);
}

/** Hides the cookie notice (tests that are not about it). */
export async function skipCookieNotice(page: Page) {
  await page.addInitScript(() => {
    try {
      localStorage.setItem("cookie-notice", "1");
    } catch {
      /* blocked */
    }
  });
}

/**
 * Opens a page that redirects on its own (e.g. the cabinet sends a signed-out
 * visitor to /login): the redirect may abort the original navigation.
 */
export async function gotoRedirecting(page: Page, url: string) {
  await page.goto(url).catch((e: Error) => {
    if (!/ERR_ABORTED|interrupted by another navigation/.test(e.message)) throw e;
  });
}

/**
 * Fills and sends the sign-up form. The dev server sometimes reloads a page
 * right after a field was filled, so the values are re-checked (and refilled)
 * just before sending.
 */
export async function signUp(page: Page, email: string, password: string) {
  const emailBox = page.getByLabel("Почта");
  const passBox = page.getByLabel(/^Пароль/);
  const consent = page.getByRole("checkbox", { name: /Принимаю/ });
  await expect(async () => {
    if ((await emailBox.inputValue()) !== email) await emailBox.fill(email);
    if ((await passBox.inputValue()) !== password) await passBox.fill(password);
    if (!(await consent.isChecked())) await consent.check();
    await page.waitForTimeout(200); // a dev reload would land here
    await expect(emailBox).toHaveValue(email, { timeout: 500 });
    await expect(passBox).toHaveValue(password, { timeout: 500 });
    await expect(consent).toBeChecked({ timeout: 500 });
  }).toPass({ timeout: 20_000 });
  await page.getByRole("button", { name: "Зарегистрироваться" }).click();
}

/**
 * Finishes a sign-up sent with signUp: the form asks to check the email, the
 * link from it confirms the address and signs in (09.12), and «Продолжить»
 * returns to the page the sign-up started from (or the cabinet).
 */
export async function finishSignUp(page: Page, email: string, since = 0) {
  await expect(page.getByRole("heading", { name: "Проверьте почту" })).toBeVisible();
  await page.goto(`/verify?token=${await mailToken(email, /Подтвердите/, since)}`);
  await page.getByRole("button", { name: "Подтвердить и войти" }).click();
  await expect(page.getByRole("heading", { name: "Почта подтверждена" })).toBeVisible();
  await page.getByRole("link", { name: /В кабинет|Продолжить/ }).click();
}

/**
 * Registers through the API, signs in with the password and opens the
 * cabinet. For tests that need a signed-in (unconfirmed) user, not the form. For
 * tests that need a signed-in user, not the form itself (the form has its
 * own tests: demo, qa-boundaries); faster and steadier (Playwright review 08.12).
 */
export async function signUpApi(page: Page, email: string, password: string) {
  const res = await page.request.post("/api/auth/register", { data: { name: "", email, password, consent: true } });
  if (!res.ok()) throw new Error(`register ${email}: ${res.status()} ${await res.text()}`);
  // Sign-up starts no session (09.12): sign in with the password.
  const csrf = (await page.context().cookies()).find((c) => c.name === "csrf_token")?.value ?? "";
  const login = await page.request.post("/api/auth/login", { data: { email, password }, headers: { "X-CSRF-Token": csrf } });
  if (!login.ok()) throw new Error(`login ${email}: ${login.status()} ${await login.text()}`);
  await page.goto("/account");
  await expect(page).toHaveURL(/\/account/);
}

/** The admin tool (`apps/api/cmd/admin`), built once by global-setup. */
export const ADMIN_BIN = path.join(os.tmpdir(), "dogovor-e2e-admin");

/** Gives a registered user a role through the admin tool, as an owner would. */
export type Role = "admin" | "lawyer" | "editor" | "user";

export function grantRole(email: string, role: Role) {
  const opts = { cwd: path.resolve(__dirname, "../../api"), env: process.env, stdio: "pipe" as const };
  const args = ["-email", email, "-role", role];
  // Without the built tool (a spec run outside global-setup) fall back to go run.
  if (existsSync(ADMIN_BIN)) execFileSync(ADMIN_BIN, args, opts);
  else execFileSync("go", ["run", "./cmd/admin", ...args], opts);
}

/** Opens the header's hamburger menu (all widths, owner 05.12) and returns the menu. */
export async function openMenu(page: Page) {
  const menu = page.getByRole("navigation", { name: "Главное меню" });
  if (!(await menu.isVisible())) await page.getByRole("banner").getByRole("button", { name: "Меню" }).click();
  await expect(menu).toBeVisible();
  return menu;
}
