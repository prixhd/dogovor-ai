import { beforeEach, describe, expect, it, vi } from "vitest";
import { passQuestion, takeQuestion } from "./aiQuestion";

function memoryStorage(): Storage {
  const m = new Map<string, string>();
  return {
    get length() { return m.size; },
    clear: () => m.clear(),
    getItem: (k) => m.get(k) ?? null,
    key: (i) => [...m.keys()][i] ?? null,
    removeItem: (k) => void m.delete(k),
    setItem: (k, v) => void m.set(k, String(v)),
  };
}

describe("question handed from the home page", () => {
  beforeEach(() => vi.stubGlobal("sessionStorage", memoryStorage()));

  it("is taken once", () => {
    passQuestion("  Покупатель не оплатил поставку  ");
    expect(takeQuestion()).toBe("Покупатель не оплатил поставку");
    expect(takeQuestion()).toBe("");
  });

  it("expires after ten minutes", () => {
    passQuestion("Вопрос");
    vi.useFakeTimers();
    vi.setSystemTime(Date.now() + 11 * 60 * 1000);
    expect(takeQuestion()).toBe("");
    vi.useRealTimers();
  });

  it("is capped at 1000 characters and ignores empty text", () => {
    passQuestion("а".repeat(1500));
    expect(takeQuestion()).toHaveLength(1000);
    passQuestion("   ");
    expect(takeQuestion()).toBe("");
  });
});
