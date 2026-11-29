import { describe, expect, it } from "vitest";
import { buildCsp, newNonce } from "./csp";

function directives(csp: string): Record<string, string[]> {
  return Object.fromEntries(csp.split(";").map((d) => d.trim().split(/\s+/)).filter((p) => p[0]).map(([k, ...v]) => [k, v]));
}

describe("content security policy", () => {
  it("allows only own and nonce-marked scripts in production", () => {
    const d = directives(buildCsp("abc123", false));
    expect(d["script-src"]).toEqual(["'self'", "'nonce-abc123'", "'strict-dynamic'"]);
    expect(d["default-src"]).toEqual(["'self'"]);
    expect(d["object-src"]).toEqual(["'none'"]);
    expect(d["frame-ancestors"]).toEqual(["'none'"]);
    expect(d["base-uri"]).toEqual(["'self'"]);
    expect(d["form-action"]).toEqual(["'self'"]);
    expect(d["connect-src"]).toEqual(["'self'"]);
    expect(d["img-src"]).toEqual(["'self'", "data:", "blob:", "https:"]);
    expect(buildCsp("abc123", false)).not.toContain("unsafe-eval");
    expect(d["report-uri"]).toEqual(["/api/csp-report"]);
  });

  it("lets the dev server's hot reload work", () => {
    const d = directives(buildCsp("n", true));
    expect(d["script-src"]).toContain("'unsafe-eval'");
    expect(d["connect-src"]).toContain("ws:");
  });

  it("makes a fresh unguessable nonce each time", () => {
    const a = newNonce();
    expect(a).toMatch(/^[A-Za-z0-9+/]{22,}={0,2}$/);
    expect(newNonce()).not.toBe(a);
  });
});
