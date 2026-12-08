import { execFileSync } from "node:child_process";
import { readdirSync } from "node:fs";
import { get } from "node:http";
import { join } from "node:path";
import { ADMIN_BIN } from "./fixtures";

// `next dev` compiles a page on its first request. Cold pages took longer
// than a test's 10 s wait, so full runs failed on whichever spec opened a
// page first (templates, lawyer chat; 08.12: articles, contract check).
// Every page under src/app is opened once before the specs, so a new page
// is warmed without editing this file; any id compiles a dynamic route.
// Production builds (E2E_BASE_URL) are compiled already and are left alone.
const ID = "00000000-0000-0000-0000-000000000000";

/** URL paths of all pages: route groups dropped, catch-alls skipped. */
export function pagePaths(appDir: string): string[] {
  const out: string[] = [];
  const walk = (dir: string, segs: string[]) => {
    for (const e of readdirSync(dir, { withFileTypes: true })) {
      if (e.isFile() && e.name === "page.tsx") out.push("/" + segs.join("/"));
      if (!e.isDirectory() || e.name.startsWith("[...") || e.name.startsWith("_")) continue;
      const seg = /^\(.*\)$/.test(e.name) ? null : /^\[.*\]$/.test(e.name) ? ID : e.name;
      walk(join(dir, e.name), seg ? [...segs, seg] : segs);
    }
  };
  walk(appDir, []);
  return out.sort();
}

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
  // The admin tool once, instead of `go run` (a compile) in every spec that
  // gives a role; without Go, grantRole falls back and says why.
  try {
    execFileSync("go", ["build", "-o", ADMIN_BIN, "./cmd/admin"], { cwd: join(__dirname, "../../api"), stdio: "pipe" });
  } catch (e) {
    console.warn(`e2e: admin tool not built (${e instanceof Error ? e.message : e})`);
  }
  if (process.env.E2E_BASE_URL) return;
  // One budget for all pages: a hung dev server must not stall the run.
  const until = Date.now() + 180_000;
  for (const p of pagePaths(join(__dirname, "../src/app"))) {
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
