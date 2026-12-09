import { describe, expect, it, vi } from "vitest";
import { announceSignOut, clearDrafts, draftKey, DRAFT_TTL_MS, loadDraft, onSignOut, pruneDrafts, saveDraft } from "./drafts";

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

describe("draft lifetime", () => {
  const day = 24 * 3600 * 1000;
  const t0 = Date.UTC(2026, 11, 9);

  it("keeps a draft for 7 days after the last change", () => {
    expect(DRAFT_TTL_MS).toBe(7 * day);
    const s = memoryStorage({});
    saveDraft("zaym", { data: { a: 1 }, edits: {} }, s, t0);
    expect(loadDraft("zaym", s, t0 + 7 * day - 1)?.data).toEqual({ a: 1 });
    saveDraft("zaym", { data: { a: 2 }, edits: {} }, s, t0 + 6 * day);
    expect(loadDraft("zaym", s, t0 + 12 * day)?.data).toEqual({ a: 2 });
  });

  it("removes an expired, undated or broken draft when it is opened", () => {
    const s = memoryStorage({ [draftKey("old")]: '{"data":{"passport":"4510"}}', [draftKey("bad")]: "{not json" });
    saveDraft("zaym", { data: {}, edits: {} }, s, t0);
    expect(loadDraft("zaym", s, t0 + 7 * day)).toBeNull();
    expect(loadDraft("old", s, t0)).toBeNull();
    expect(loadDraft("bad", s, t0)).toBeNull();
    expect(s.length).toBe(0);
  });

  it("prunes expired drafts of every template and keeps the rest", () => {
    const s = memoryStorage({ [draftKey("undated")]: "{}", theme: "dark" });
    saveDraft("old", { data: {}, edits: {} }, s, t0);
    saveDraft("fresh", { data: {}, edits: {} }, s, t0 + 5 * day);
    pruneDrafts(s, t0 + 8 * day);
    expect(s.getItem(draftKey("old"))).toBeNull();
    expect(s.getItem(draftKey("undated"))).toBeNull();
    expect(s.getItem(draftKey("fresh"))).not.toBeNull();
    expect(s.getItem("theme")).toBe("dark");
  });
});
