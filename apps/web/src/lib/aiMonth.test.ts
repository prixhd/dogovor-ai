import { describe, expect, it } from "vitest";
import { aiMonthRows, budgetWithoutPrice, ceilingUsed, type AIMonth } from "./aiMonth";

const base: AIMonth = { requests: 1200, tokens: 450000, costRub: 90.5, budgetRub: 0, tokenLimit: 0, provider: "gigachat", model: "GigaChat" };

describe("monthly AI spending", () => {
  it("has no ceiling share without ceilings", () => {
    expect(ceilingUsed(base)).toBeNull();
  });
  it("takes the tightest ceiling and caps at 100", () => {
    expect(ceilingUsed({ ...base, budgetRub: 1000 })).toBe(9);
    expect(ceilingUsed({ ...base, budgetRub: 1000, tokenLimit: 500000 })).toBe(90);
    expect(ceilingUsed({ ...base, tokenLimit: 100000 })).toBe(100);
  });
  it("warns about a ruble ceiling without a price", () => {
    expect(budgetWithoutPrice({ ...base, budgetRub: 1000 })).toBe(true);
    expect(budgetWithoutPrice({ ...base, budgetRub: 1000, priceRubPer1K: 0.2 })).toBe(false);
    expect(budgetWithoutPrice(base)).toBe(false);
  });
  it("shows the ceilings next to the totals", () => {
    const rows = aiMonthRows({ ...base, budgetRub: 3000, tokenLimit: 1000000 });
    expect(rows.find((r) => r.label === "Расход")?.value).toMatch(/90,5.*из.*3\s?000/);
    expect(rows.find((r) => r.label === "Токенов")?.value).toMatch(/450\s?000 из 1\s?000\s?000/);
    expect(rows.find((r) => r.label === "Модель")?.value).toBe("gigachat, GigaChat");
  });
});

it("counts active and disputed amounts once and keeps them separate from usage", () => {
  const m = { ...base, budgetRub: 200, activeRub: 5, pendingRub: 4.5, activeTokens: 10, pendingTokens: 40, pendingCount: 1 };
  expect(ceilingUsed(m)).toBe(50);
  expect(ceilingUsed({ ...m, tokenLimit: 450050 })).toBe(100);
  expect(ceilingUsed({ ...base, budgetRub: 100, costRub: 99.99 })).toBe(99);
  expect(aiMonthRows(m).find(r => r.label === "На сверке")?.value).toContain("4,5");
  expect(aiMonthRows(m).find(r => r.label === "Расход")?.value).toContain("90,5");
});
