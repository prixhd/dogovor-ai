import { createHash } from "node:crypto";
import { describe, expect, it } from "vitest";
import { buildCsp, isStrictPath, newNonce, themeHash } from "./csp";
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
    expect(d["connect-src"]).toEqual(["'self'"]);
    expect(d["img-src"]).toEqual(["'self'", "data:", "blob:", "https:"]);
    expect(d["report-uri"]).toEqual(["/api/csp-report"]);
    expect(buildCsp({ nonce: "abc123", themeHash: "sha256-h", dev: false })).not.toContain("unsafe-eval");
  });

  // Cached pages are one HTML for everyone, so they can't carry a per-request
  // nonce; a hash would switch 'unsafe-inline' off (CSP spec), so none is added.
  it("public policy: inline scripts allowed, no nonce, no hash", () => {
    const csp = buildCsp({ dev: false });
    expect(directives(csp)["script-src"]).toEqual(["'self'", "'unsafe-inline'"]);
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
