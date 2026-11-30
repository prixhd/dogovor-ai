import { describe, expect, it } from "vitest";
import { heroDefaults, plural, probationOptions, probationText, shown } from "./heroSheet";

describe("hero sheet", () => {
  it("states the probation term with the right word form and the article", () => {
    expect(probationText(1)).toBe("Работнику устанавливается испытание сроком 1 месяц (ст. 70 ТК РФ).");
    expect(probationText(2)).toBe("Работнику устанавливается испытание сроком 2 месяца (ст. 70 ТК РФ).");
    expect(probationText(3)).toBe("Работнику устанавливается испытание сроком 3 месяца (ст. 70 ТК РФ).");
  });

  it("says there is no probation when the term is zero", () => {
    expect(probationText(0)).toBe("Испытание при приёме на работу не устанавливается.");
  });

  it("offers only terms the law allows for an ordinary employee (art. 70: up to 3 months)", () => {
    expect(Math.max(...probationOptions)).toBeLessThanOrEqual(3);
    expect(probationOptions).toContain(heroDefaults.probation);
  });

  it("picks the Russian word form for any count", () => {
    const f = (n: number) => plural(n, "месяц", "месяца", "месяцев");
    expect([1, 2, 4, 5, 11, 12, 14, 21, 22, 25, 111].map(f)).toEqual([
      "месяц", "месяца", "месяца", "месяцев", "месяцев", "месяцев", "месяцев", "месяц", "месяца", "месяцев", "месяцев",
    ]);
  });

  it("shows a blank line for an empty field", () => {
    expect(shown("  ")).toBe("________");
    expect(shown(" ООО «Ромашка» ")).toBe("ООО «Ромашка»");
  });
});
