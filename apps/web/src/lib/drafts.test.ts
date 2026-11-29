import { describe, expect, it } from "vitest";
import { clearDrafts, draftKey } from "./drafts";

function memoryStorage(init: Record<string, string>): Storage {
  const m = new Map(Object.entries(init));
  return {
    get length() {
      return m.size;
    },
    key: (i) => [...m.keys()][i] ?? null,
    getItem: (k) => m.get(k) ?? null,
    setItem: (k, v) => void m.set(k, v),
    removeItem: (k) => void m.delete(k),
    clear: () => m.clear(),
  };
}

describe("questionnaire drafts", () => {
  it("removes every draft and keeps other settings on sign-out", () => {
    const s = memoryStorage({ [draftKey("trudovoy")]: '{"data":{"passport":"4510"}}', [draftKey("zaym")]: "{}", theme: "dark", "catalog-view": "list" });
    clearDrafts(s);
    expect(s.getItem(draftKey("trudovoy"))).toBeNull();
    expect(s.getItem(draftKey("zaym"))).toBeNull();
    expect(s.getItem("theme")).toBe("dark");
    expect(s.getItem("catalog-view")).toBe("list");
  });

  it("does not throw when storage is unavailable", () => {
    const broken = { get length(): number { throw new Error("blocked"); } } as unknown as Storage;
    expect(() => clearDrafts(broken)).not.toThrow();
  });
});
