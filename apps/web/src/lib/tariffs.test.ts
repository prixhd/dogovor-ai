import { describe, expect, it } from "vitest";
import { compareRows, defaultLimits, parseLimits, plans, questions } from "./tariffs";

describe("questions", () => {
  it("declines the word by the number", () => {
    const cases: [number, string][] = [[1, "1 вопрос"], [2, "2 вопроса"], [5, "5 вопросов"], [11, "11 вопросов"], [14, "14 вопросов"], [21, "21 вопрос"], [22, "22 вопроса"], [25, "25 вопросов"], [111, "111 вопросов"]];
    for (const [n, want] of cases) expect(questions(n)).toBe(want);
  });
});

describe("plans", () => {
  const list = plans({ guest: 5, user: 30, checkCost: 5 });
  it("has three tariffs, only the free one works today", () => {
    expect(list.map((p) => p.id)).toEqual(["free", "standard", "business"]);
    expect(list.map((p) => p.soon)).toEqual([false, true, true]);
    expect(list[0].price).toBe("0 ₽");
    expect(list[1].price).toBe("Цена уточняется");
  });
  it("puts the server limits into the free tariff", () => {
    const text = list[0].features.join(" ");
    expect(text).toContain("гостю 5 вопросов в день");
    expect(text).toContain("после входа 30 вопросов в день");
  });
  it("says which free features need an account", () => {
    const text = list[0].features.join(" ");
    expect(text).toMatch(/После входа: скачивание DOCX/);
    expect(text).toMatch(/После входа: составление документа ИИ и проверка договора/);
  });
  it("promises nothing that does not exist", () => {
    const paid = list.slice(1).flatMap((p) => p.features).join(" ");
    expect(paid).not.toMatch(/очеред|юрист/i);
  });
});

describe("compareRows", () => {
  it("has three values per row, the limits and no dash cells", () => {
    const rows = compareRows(defaultLimits);
    for (const r of rows) {
      expect(r.values).toHaveLength(3);
      expect(r.values).not.toContain("—");
    }
    expect(rows.map((r) => r.values[0]).join(" ")).toContain("30");
  });
});

describe("parseLimits", () => {
  it("accepts positive integers only", () => {
    expect(parseLimits({ guest: 3, user: 10, checkCost: 5 })).toEqual({ guest: 3, user: 10, checkCost: 5 });
    expect(parseLimits({ guest: "x", user: -1 })).toBeNull();
    expect(parseLimits(null)).toBeNull();
  });
});
