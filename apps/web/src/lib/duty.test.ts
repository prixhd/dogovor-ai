import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { dutyParams, stateDuty, type Court, type Kind } from "./duty";

// The same cases check the server's copy (apps/api/internal/calc/duty.go):
// the AI chat and this calculator must give the same sums and formulas.
const shared: { court: Court; kind: Kind; amount: number; duty: number; article: string; formula: string }[] = JSON.parse(
  readFileSync(new URL("../../../api/internal/calc/testdata/duty-cases.json", import.meta.url), "utf8"),
);

describe("state duty, cases shared with the server", () => {
  it("has the cases", () => expect(shared.length).toBeGreaterThan(80));
  it.each(shared.map((c) => [c.court, c.kind, c.amount, c] as const))("%s %s %d", (court, kind, amount, c) => {
    expect(stateDuty(court, kind, amount)).toEqual({ duty: c.duty, article: c.article, formula: c.formula });
  });
});

describe("dutyParams (calculator link from the AI chat)", () => {
  it("takes the values from the link", () => {
    expect(dutyParams({ amount: "500000", court: "arbitration", kind: "order" })).toEqual({ amount: 500000, court: "arbitration", kind: "order" });
  });
  it("falls back to the defaults on anything else", () => {
    expect(dutyParams({})).toEqual({ amount: null, court: "general", kind: "claim" });
    expect(dutyParams({ amount: "-5", court: "x", kind: "appeal" })).toEqual({ amount: null, court: "general", kind: "claim" });
    expect(dutyParams({ amount: ["700000", "1"], court: ["arbitration"] })).toEqual({ amount: 700000, court: "arbitration", kind: "claim" });
    expect(dutyParams({ amount: "1e400" }).amount).toBeNull();
    expect(dutyParams({ amount: "12abc" }).amount).toBeNull();
  });
});

describe("state duty, courts of general jurisdiction (art. 333.19)", () => {
  it.each([
    [50_000, 4_000],
    [100_000, 4_000],
    [250_000, 8_500], // 4 000 + 3% of 150 000
    [300_000, 10_000],
    [400_000, 12_500], // 10 000 + 2.5% of 100 000
    [1_000_000, 25_000],
    [2_000_000, 35_000], // 25 000 + 1% of 1 000 000
    [8_000_000, 80_000],
    [24_000_000, 136_000],
    [100_000_000, 314_000],
    [1_000_000_000, 900_000], // capped
  ])("claim of %i ₽ → %i ₽", (amount, duty) => {
    expect(stateDuty("general", "claim", amount).duty).toBe(duty);
  });

  it("charges half for a court order", () => {
    expect(stateDuty("general", "order", 250_000).duty).toBe(4_250);
  });
});

describe("state duty, arbitration courts (art. 333.21)", () => {
  it.each([
    [100_000, 10_000],
    [500_000, 30_000], // 10 000 + 5% of 400 000
    [1_000_000, 55_000],
    [5_000_000, 175_000], // 55 000 + 3% of 4 000 000
    [10_000_000, 325_000],
    [50_000_000, 725_000],
    [5_000_000_000, 10_000_000], // capped
  ])("claim of %i ₽ → %i ₽", (amount, duty) => {
    expect(stateDuty("arbitration", "claim", amount).duty).toBe(duty);
  });

  it("charges half for a court order, at most 8 000 ₽", () => {
    expect(stateDuty("arbitration", "order", 100_000).duty).toBe(5_000);
    expect(stateDuty("arbitration", "order", 1_000_000).duty).toBe(8_000);
  });
});

describe("state duty, details", () => {
  it("rounds to whole rubles", () => {
    expect(stateDuty("general", "claim", 100_001.5).duty).toBe(4_000);
    expect(stateDuty("general", "claim", 100_050).duty).toBe(4_002); // 4 000 + 1.5
  });

  it("names the article and explains the formula", () => {
    const r = stateDuty("general", "claim", 250_000);
    expect(r.article).toBe("ст. 333.19 НК РФ");
    expect(r.formula).toContain("4 000");
    expect(r.formula).toContain("3%");
  });

  it("rejects a non-positive amount", () => {
    expect(() => stateDuty("general", "claim", 0)).toThrow();
  });
});
