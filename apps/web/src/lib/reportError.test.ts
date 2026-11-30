import { beforeEach, describe, expect, it, vi } from "vitest";
import { buildReport, isNoise, reportError, resetReportsForTest } from "./reportError";

describe("buildReport", () => {
  it("keeps message, stack and the path without query", () => {
    const err = new Error("boom");
    err.stack = "Error: boom\n    at f (page.tsx:1)";
    expect(buildReport("browser", err, "/d/123?token=abc#x")).toEqual({
      source: "browser",
      message: "boom",
      stack: "Error: boom\n    at f (page.tsx:1)",
      path: "/d/123",
    });
  });

  it("adds Next.js error digest to match the server report", () => {
    const err = Object.assign(new Error("boom"), { digest: "123456" });
    expect(buildReport("browser", err, "/").message).toBe("boom (digest 123456)");
  });

  it("accepts anything thrown and cuts long texts", () => {
    const r = buildReport("browser", "x".repeat(5000), "/");
    expect(r.message.length).toBeLessThanOrEqual(1000);
    expect(r.stack).toBe("");
    expect(buildReport("browser", { reason: 1 }, "/").message).toBe("[object Object]");
    expect(buildReport("browser", null, "/").message).toBe("Неизвестная ошибка");
  });
});

describe("reportError", () => {
  beforeEach(() => {
    resetReportsForTest();
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(new Response(null, { status: 204 }))));
  });

  it("posts to the API once per distinct error and never throws", async () => {
    reportError("browser", new Error("same"), "/a");
    reportError("browser", new Error("same"), "/a");
    reportError("browser", new Error("other"), "/a");
    const calls = vi.mocked(fetch).mock.calls;
    expect(calls).toHaveLength(2);
    const [url, init] = calls[0];
    expect(url).toBe("/api/client-errors");
    expect(init?.method).toBe("POST");
    expect(init?.keepalive).toBe(true);
    expect(JSON.parse(String(init?.body)).message).toBe("same");

    vi.mocked(fetch).mockImplementation(() => Promise.reject(new Error("offline")));
    expect(() => reportError("browser", new Error("third"), "/a")).not.toThrow();
  });

  it("sends at most 10 reports in 10 minutes, then again", () => {
    vi.useFakeTimers();
    try {
      for (let i = 0; i < 30; i++) reportError("browser", new Error(`e${i}`), "/");
      expect(vi.mocked(fetch).mock.calls).toHaveLength(10);
      vi.advanceTimersByTime(10 * 60 * 1000 + 1);
      reportError("browser", new Error("later"), "/");
      expect(vi.mocked(fetch).mock.calls).toHaveLength(11);
    } finally {
      vi.useRealTimers();
    }
  });
});

describe("isNoise", () => {
  it("skips browser extensions, ResizeObserver warnings and opaque cross-site errors", () => {
    const ext = new Error("x");
    ext.stack = "Error: x\n    at chrome-extension://abc/content.js:1:1";
    expect(isNoise(ext)).toBe(true);
    expect(isNoise(new Error("ResizeObserver loop completed with undelivered notifications."))).toBe(true);
    expect(isNoise("Script error.")).toBe(true);
    const moz = new Error("y");
    moz.stack = "y@moz-extension://abc/x.js:1:1";
    expect(isNoise(moz)).toBe(true);
  });

  it("keeps real errors of the site", () => {
    const own = new Error("Cannot read properties of undefined");
    own.stack = "TypeError: ...\n    at render (http://localhost:3000/_next/static/chunks/page.js:1:1)";
    expect(isNoise(own)).toBe(false);
  });
});
