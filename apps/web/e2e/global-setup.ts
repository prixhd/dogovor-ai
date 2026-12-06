import { get } from "node:http";

// `next dev` compiles a page on its first request. Right after a restart the
// admin pages took longer than a test's 10 s wait, so the first full run
// failed in templates.spec and lawyer-chat.spec and the second passed. Open
// the slow pages once before the specs; any id compiles a dynamic route.
// Production builds (E2E_BASE_URL) are compiled already and are left alone.
const pages = [
  "/admin",
  "/admin/templates",
  "/admin/templates/new",
  "/admin/templates/zaym",
  "/admin/lawyer",
  "/admin/lawyer/00000000-0000-0000-0000-000000000000",
  "/admin/articles",
  "/admin/articles/00000000-0000-0000-0000-000000000000",
  "/admin/users",
  "/admin/audit",
  "/admin/key-rates",
  "/admin/duty-requisites",
  "/account",
  "/account/lawyer",
  "/account/chat",
  "/ai",
  "/c/zaym",
  // A drafted document opens here; cold, it compiled in 21 s, longer than
  // ai-section.spec's 20 s wait on a fresh dev build.
  "/d/00000000-0000-0000-0000-000000000000",
];

// node:http, not fetch: fetch always sends Sec-Fetch-Mode: cors, and the
// middleware answers such a "router data request" 204 without compiling
// the page (lib/csp.ts, isDataRequest).
function load(path: string, timeout: number): Promise<number> {
  return new Promise((resolve, reject) => {
    const req = get((process.env.E2E_DEV_URL ?? "http://localhost:3000") + path, { headers: { accept: "text/html" }, timeout }, (res) => {
      res.resume();
      res.on("end", () => resolve(res.statusCode ?? 0));
    });
    req.on("timeout", () => req.destroy(new Error("timed out")));
    req.on("error", reject);
  });
}

export default async function globalSetup() {
  if (process.env.E2E_BASE_URL) return;
  // One budget for all pages: a hung dev server must not stall the run.
  const until = Date.now() + 180_000;
  for (const p of pages) {
    const left = until - Date.now();
    if (left <= 0) {
      console.warn("e2e warm-up: out of time, the rest compile on first use");
      return;
    }
    try {
      const status = await load(p, left);
      if (status >= 400 && status !== 404) console.warn(`e2e warm-up: ${p} answered ${status}`);
    } catch (e) {
      console.warn(`e2e warm-up: ${p} failed: ${e instanceof Error ? e.message : e}`);
    }
  }
}
