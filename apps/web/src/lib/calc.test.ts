import { describe, expect, it } from "vitest";
import { currentRate, formatDate, formatRate, formatRub, isRub, resultText, type CalcResult } from "./calc";

describe("formatting", () => {
  it("formats rubles with spaces and a comma", () => {
    expect(formatRub("17500.01")).toBe("17 500,01 ₽");
    expect(formatRub("0.50")).toBe("0,50 ₽");
    expect(formatRub("1234567.00")).toBe("1 234 567,00 ₽");
  });
  it("formats rates and dates", () => {
    expect(formatRate("21.00")).toBe("21 %");
    expect(formatRate("16.50")).toBe("16,5 %");
    expect(formatRate("7.25")).toBe("7,25 %");
    expect(formatDate("2024-01-05")).toBe("05.01.2024");
  });
  it("accepts amounts the server accepts", () => {
    for (const ok of ["100000", "100 000", "150 000,50", "0,01", "1234.5"]) expect(isRub(ok)).toBe(true);
    for (const bad of ["", "0", "-5", "1,234", "abc", "12,345", "+5", "10000000000,01"]) expect(isRub(bad)).toBe(false);
    expect(isRub("10 000 000 000")).toBe(true);
    expect(isRub("100\u202f000")).toBe(true);
  });
});

describe("resultText", () => {
  it("lists periods and the total for copying", () => {
    const r: CalcResult = { periods: [{ from: "2024-01-01", to: "2024-07-28", days: 210, yearDays: 366, rate: "16.00", debt: "100000.00", interest: "9180.33" }], interest: "9180.33", debtEnd: "100000.00" };
    const text = resultText(r, {
      amount: "100 000",
      from: "2024-01-01",
      to: "2024-07-28",
      payments: [{ date: "2024-03-01", amount: "10 000" }],
      increases: [],
      excludeMoratorium: true,
      ratesNote: "ключевая ставка Банка России, источник cbr.ru",
    });
    expect(text).toContain("Частичные оплаты: 01.03.2024 — 10 000 ₽");
    expect(text).toContain("Период с 01.04.2022 по 01.10.2022 исключён");
    expect(text).toContain("Ставки: ключевая ставка Банка России");
    expect(text).toContain("Расчёт справочный");
    expect(text).toContain("Расчёт процентов по ст. 395 ГК РФ");
    expect(text).toContain("01.01.2024 – 28.07.2024: 210 дн., 16 %, 366 дн. в году, долг 100 000,00 ₽, проценты 9 180,33 ₽");
    expect(text).toContain("Итого проценты: 9 180,33 ₽");
  });
});

describe("currentRate", () => {
  it("ignores rates that start in the future", () => {
    const rates = [{ from: "2026-07-27", rate: "14.00" }, { from: "2026-12-22", rate: "13.50" }];
    expect(currentRate(rates, "2026-11-29")).toEqual({ from: "2026-07-27", rate: "14.00" });
    expect(currentRate(rates, "2026-12-22")?.rate).toBe("13.50");
    expect(currentRate([], "2026-11-29")).toBeUndefined();
  });
});
