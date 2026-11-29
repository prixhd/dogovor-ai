import { describe, expect, it } from "vitest";
import { compareRows, defaultLimits, plans } from "./tariffs";

describe("plans", () => {
  const list = plans({ guest: 5, user: 30, checkCost: 5 });
  it("has three tariffs, only the free one works today", () => {
    expect(list.map((p) => p.id)).toEqual(["free", "standard", "business"]);
    expect(list.map((p) => p.soon)).toEqual([false, true, true]);
    expect(list[0].price).toBe("0 ₽");
    expect(list[1].price).toBe("Цена уточняется");
    expect(list[2].price).toBe("Цена уточняется");
  });
  it("puts the server limits into the free tariff", () => {
    const text = list[0].features.join(" ");
    expect(text).toContain("5 вопросов в день");
    expect(text).toContain("30 вопросов в день");
  });
});

describe("compareRows", () => {
  it("has three values per row and the limits", () => {
    const rows = compareRows(defaultLimits);
    expect(rows.length).toBeGreaterThan(4);
    for (const r of rows) expect(r.values).toHaveLength(3);
    expect(rows.map((r) => r.values[0]).join(" ")).toContain("30");
  });
});
