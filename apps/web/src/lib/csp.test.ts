import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { buildCsp, isDataRequest, isStrictPath, needsFullLoad, newNonce, themeHash } from "./csp";
import { themeScript } from "./themeScript";

function directives(csp: string): Record<string, string[]> {
  return Object.fromEntries(csp.split(";").map((d) => d.trim().split(/\s+/)).filter((p) => p[0]).map(([k, ...v]) => [k, v]));
}

describe("content security policy", () => {
  it("strict policy: own scripts, this request's nonce and the theme script's hash", () => {
    const d = directives(buildCsp({ nonce: "abc123", themeHash: "sha256-h", dev: false }));
    expect(d["script-src"]).toEqual(["'self'", "'nonce-abc123'", "'strict-dynamic'", "'sha256-h'"]);
    expect(d["default-src"]).toEqual(["'self'"]);
    expect(d["object-src"]).toEqual(["'none'"]);
    expect(d["frame-ancestors"]).toEqual(["'none'"]);
    expect(d["base-uri"]).toEqual(["'self'"]);
    expect(d["form-action"]).toEqual(["'self'"]);
    expect(d["connect-src"]).toEqual(["'self'", "https://smartcaptcha.yandexcloud.net"]);
    expect(d["frame-src"]).toEqual(["'self'", "https://smartcaptcha.yandexcloud.net"]);
    expect(d["img-src"]).toEqual(["'self'", "data:", "blob:", "https:"]);
    expect(d["report-uri"]).toEqual(["/api/csp-report"]);
    expect(buildCsp({ nonce: "abc123", themeHash: "sha256-h", dev: false })).not.toContain("unsafe-eval");
  });

  // Cached pages are one HTML for everyone, so they can't carry a per-request
  // nonce; a hash would switch 'unsafe-inline' off (CSP spec), so none is added.
  it("public policy: inline scripts allowed, no nonce, no hash", () => {
    const csp = buildCsp({ dev: false });
    expect(directives(csp)["script-src"]).toEqual(["'self'", "'unsafe-inline'", "https://smartcaptcha.yandexcloud.net"]);
    expect(csp).not.toContain("nonce-");
    expect(csp).not.toContain("sha256-");
  });

  it("both policies differ only in script-src", () => {
    const strict = directives(buildCsp({ nonce: "n", themeHash: "sha256-h", dev: false }));
    const pub = directives(buildCsp({ dev: false }));
    delete strict["script-src"];
    delete pub["script-src"];
    expect(pub).toEqual(strict);
  });

  it("lets the dev server's hot reload work", () => {
    const d = directives(buildCsp({ nonce: "n", themeHash: "sha256-h", dev: true }));
    expect(d["script-src"]).toContain("'unsafe-eval'");
    expect(d["connect-src"]).toContain("ws:");
  });

  it("makes a fresh unguessable nonce each time", () => {
    const a = newNonce();
    expect(a).toMatch(/^[A-Za-z0-9+/]{22,}={0,2}$/);
    expect(newNonce()).not.toBe(a);
  });

  it("hashes the theme script as browsers do", async () => {
    expect(await themeHash()).toBe(`sha256-${createHash("sha256").update(themeScript).digest("base64")}`);
  });
});

describe("which paths keep the strict policy", () => {
  it.each(["/account", "/account/cards", "/admin", "/admin/templates/x", "/c/zaym", "/d/1", "/check", "/check/abc", "/ai", "/login", "/register", "/forgot", "/reset", "/verify", "/ui"])("%s is strict", (p) => {
    expect(isStrictPath(p)).toBe(true);
  });
  it.each(["/", "/catalog", "/tariffs", "/contacts", "/articles", "/articles/x", "/calculator", "/legal/terms", "/no-such-page", "/cards", "/c", "/checklist", "/aim"])("%s is public", (p) => {
    expect(isStrictPath(p)).toBe(false);
  });
});

// A client-side navigation keeps the CSP of the page it started on. Data
// requests (RSC) for a private page coming from a public page are answered
// without data, so the router loads a new document under the strict policy.
describe("needsFullLoad", () => {
  const rsc = (path: string, from: string | null) => needsFullLoad(path, { data: true, referer: from === null ? null : `https://d.ai${from}` });
  it("public → private data request: full load", () => {
    expect(rsc("/login", "/")).toBe(true);
    expect(rsc("/c/zaym", "/catalog")).toBe(true);
    expect(rsc("/account", "/articles/x")).toBe(true);
  });
  it("no referer: full load (safe default)", () => {
    expect(rsc("/account", null)).toBe(true);
    expect(needsFullLoad("/account", { data: true, referer: "not a url" })).toBe(true);
  });
  it("private → private, any → public, and documents: as usual", () => {
    expect(rsc("/account/cards", "/account")).toBe(false);
    expect(rsc("/c/zaym", "/login")).toBe(false);
    expect(rsc("/catalog", "/")).toBe(false);
    expect(rsc("/catalog", "/account")).toBe(false);
    expect(needsFullLoad("/account", { data: false, referer: "https://d.ai/" })).toBe(false);
  });
});

// Next strips its RSC headers before middleware runs, so a data request is
// told apart from a page load by the browser's own Fetch Metadata.
describe("isDataRequest", () => {
  const h = (o: Record<string, string>) => new Headers(o);
  it("a page load is not a data request", () => {
    expect(isDataRequest(h({ "sec-fetch-mode": "navigate", accept: "text/html,*/*" }))).toBe(false);
  });
  it("a router fetch is", () => {
    expect(isDataRequest(h({ "sec-fetch-mode": "cors", "sec-fetch-site": "same-origin", accept: "*/*" }))).toBe(true);
    expect(isDataRequest(h({ "sec-fetch-mode": "same-origin", "sec-fetch-site": "same-origin" }))).toBe(true);
  });
  it("a fetch from outside the site is not (Node's fetch: mode cors, no Sec-Fetch-Site)", () => {
    expect(isDataRequest(h({ "sec-fetch-mode": "cors" }))).toBe(false);
    expect(isDataRequest(h({ "sec-fetch-mode": "no-cors", "sec-fetch-site": "cross-site" }))).toBe(false);
  });
  // Every current browser sends Sec-Fetch-Mode; clients without it (crawlers,
  // curl, monitoring) are treated as page loads and get the page as before.
  it("no Fetch Metadata: treated as a page load", () => {
    expect(isDataRequest(h({ accept: "*/*" }))).toBe(false);
    expect(isDataRequest(h({}))).toBe(false);
  });
});
