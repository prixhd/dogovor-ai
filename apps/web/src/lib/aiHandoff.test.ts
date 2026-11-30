import { beforeEach, describe, expect, it, vi } from "vitest";
import { handoffText, mergePrefill, saveHandoff, takeHandoff } from "./aiHandoff";
import type { Template } from "./template";

const t = {
  slug: "zaym",
  title: "Договор займа",
  steps: [
    { id: "s", title: "S", fields: [
      { id: "city", label: "Город", type: "text", default: "Москва" },
      { id: "amount", label: "Сумма", type: "money" },
      { id: "lender.name", label: "ФИО", type: "text" },
    ] },
  ],
} as unknown as Template;

// The tests run in Node: an in-memory sessionStorage.
function memoryStorage() {
  const m = new Map<string, string>();
  return { getItem: (k: string) => m.get(k) ?? null, setItem: (k: string, v: string) => void m.set(k, v), removeItem: (k: string) => void m.delete(k), clear: () => m.clear() };
}

describe("handoff from chat to constructor", () => {
  beforeEach(() => vi.stubGlobal("sessionStorage", memoryStorage()));

  it("joins the user's messages, newest last, within 2000 characters", () => {
    const text = handoffText([
      { role: "user", content: "Друг взял в долг 150 тысяч" },
      { role: "assistant", content: "Ответ ИИ, его не берём" },
      { role: "user", content: "Вернёт через год" },
    ]);
    expect(text).toBe("Друг взял в долг 150 тысяч\nВернёт через год");
    expect(handoffText([{ role: "user", content: "x".repeat(5000) }]).length).toBe(2000);
  });

  it("is taken once, only for the suggested document", () => {
    saveHandoff("zaym", "Друг взял в долг 150 тысяч");
    expect(takeHandoff("podryad")).toBeNull();
    expect(takeHandoff("zaym")).toBe("Друг взял в долг 150 тысяч");
    expect(takeHandoff("zaym")).toBeNull();
  });

  it("expires after an hour", () => {
    sessionStorage.setItem("ai-handoff", JSON.stringify({ slug: "zaym", text: "старый рассказ", at: Date.now() - 2 * 3600_000 }));
    expect(takeHandoff("zaym")).toBeNull();
  });
});

describe("mergePrefill", () => {
  it("fills empty fields and defaults, never what the user typed", () => {
    const { data, filled } = mergePrefill(t, { city: "Москва", "lender.name": "Петров" }, { city: "Казань", amount: "150000", "lender.name": "Иванов" });
    expect(data).toEqual({ city: "Казань", amount: "150000", "lender.name": "Петров" });
    expect(filled.sort()).toEqual(["amount", "city"]);
  });

  it("ignores fields the template does not have", () => {
    const { data, filled } = mergePrefill(t, {}, { hack: "x" });
    expect(data).toEqual({});
    expect(filled).toEqual([]);
  });
});
