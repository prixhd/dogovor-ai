import { describe, expect, it } from "vitest";
import { cookieNoticeSeen, markCookieNoticeSeen } from "./cookieNotice";

function store(): Storage {
  const m = new Map<string, string>();
  return { length: 0, key: () => null, clear: () => m.clear(), getItem: (k) => m.get(k) ?? null, setItem: (k, v) => void m.set(k, v), removeItem: (k) => void m.delete(k) };
}

describe("cookie notice", () => {
  it("is shown until dismissed", () => {
    const s = store();
    expect(cookieNoticeSeen(s)).toBe(false);
    markCookieNoticeSeen(s);
    expect(cookieNoticeSeen(s)).toBe(true);
  });

  it("shows when storage is blocked and does not throw", () => {
    const blocked = { getItem: () => { throw new Error("blocked"); }, setItem: () => { throw new Error("blocked"); } } as unknown as Storage;
    expect(cookieNoticeSeen(blocked)).toBe(false);
    expect(() => markCookieNoticeSeen(blocked)).not.toThrow();
  });
});
