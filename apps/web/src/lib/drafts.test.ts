import { describe, expect, it, vi } from "vitest";
import { announceSignOut, clearDrafts, draftKey, onSignOut } from "./drafts";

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

describe("sign-out across tabs", () => {
  it("clears drafts and notifies this and other tabs", () => {
    const store = new Map<string, string>([[draftKey("x"), "{}"], ["theme", "dark"]]);
    const ls = {
      get length() { return store.size; },
      key: (i: number) => [...store.keys()][i] ?? null,
      getItem: (k: string) => store.get(k) ?? null,
      setItem: (k: string, v: string) => void store.set(k, v),
      removeItem: (k: string) => void store.delete(k),
    };
    const target = new EventTarget();
    vi.stubGlobal("localStorage", ls);
    vi.stubGlobal("window", target);
    let calls = 0;
    const off = onSignOut(() => calls++);
    announceSignOut();
    expect(store.has(draftKey("x"))).toBe(false);
    expect(store.get("theme")).toBe("dark");
    expect(calls).toBe(1);
    // Another tab's sign-out arrives as a storage event.
    const e = Object.assign(new Event("storage"), { key: "signed-out" });
    target.dispatchEvent(e);
    expect(calls).toBe(2);
    off();
    announceSignOut();
    expect(calls).toBe(2);
    vi.unstubAllGlobals();
  });
});
