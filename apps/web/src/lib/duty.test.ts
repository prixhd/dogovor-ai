import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { arbitrationKinds, courtRateRows, dutyParams, hasSlip, needsAmount, parseRatesAnswer, stateDuty, type Court, type DutyRates, type Kind, type Party } from "./duty";

// The seed rates (the database starts with them; the server reads the same file).
const R: DutyRates = JSON.parse(readFileSync(new URL("../../../api/internal/calc/rates_default.json", import.meta.url), "utf8"));

// The same cases check the server's copy (apps/api/internal/calc/duty.go):
// the AI chat and this calculator must give the same sums and formulas.
const shared: { court: Court; kind: Kind; amount: number; party: Party; duty: number; article: string; formula: string }[] = JSON.parse(
  readFileSync(new URL("../../../api/internal/calc/testdata/duty-cases.json", import.meta.url), "utf8"),
);

describe("state duty, cases shared with the server", () => {
  it("has the cases", () => expect(shared.length).toBeGreaterThan(80));
  it.each(shared.map((c) => [c.court, c.kind, c.amount, c.party, c] as const))("%s %s %d %s", (court, kind, amount, party, c) => {
    expect(stateDuty(R, court, kind, needsAmount(kind) ? amount : null, party)).toEqual({ duty: c.duty, article: c.article, formula: c.formula });
  });
});

describe("dutyParams (calculator link from the AI chat)", () => {
  it("takes the values from the link", () => {
    expect(dutyParams({ amount: "500000", court: "arbitration", kind: "order" })).toEqual({ amount: 500000, court: "arbitration", kind: "order", party: "person" });
    expect(dutyParams({ court: "arbitration", kind: "supreme", party: "org" })).toMatchObject({ kind: "supreme", party: "org" });
    expect(dutyParams({ court: "general", kind: "supreme" }).kind).toBe("claim");
  });
  it("falls back to the defaults on anything else", () => {
    expect(dutyParams({})).toEqual({ amount: null, court: "general", kind: "claim", party: "person" });
    expect(dutyParams({ amount: "-5", court: "x", kind: "appeal" })).toEqual({ amount: null, court: "general", kind: "claim", party: "person" });
    expect(dutyParams({ amount: ["700000", "1"], court: ["arbitration"] })).toEqual({ amount: 700000, court: "arbitration", kind: "claim", party: "person" });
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
    expect(stateDuty(R, "general", "claim", amount, "person").duty).toBe(duty);
  });

  it("charges half for a court order", () => {
    expect(stateDuty(R, "general", "order", 250_000, "person").duty).toBe(4_250);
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
    expect(stateDuty(R, "arbitration", "claim", amount, "person").duty).toBe(duty);
  });

  // Art. 333.21 subp. 3: half the claim duty, but at least 8 000 ₽ (the
  // court's calculator gives the same).
  it("charges half for a court order, at least 8 000 ₽", () => {
    expect(stateDuty(R, "arbitration", "order", 100_000, "person").duty).toBe(8_000);
    expect(stateDuty(R, "arbitration", "order", 500_000, "person").duty).toBe(15_000);
    expect(stateDuty(R, "arbitration", "order", 1_000_000, "person").duty).toBe(27_500);
  });

  it("matches the court for 1 000 000 ₽", () => {
    expect(stateDuty(R, "arbitration", "claim", 1_000_000, "person").duty).toBe(55_000);
  });

  it("knows which kinds need the claim price and which get our slip", () => {
    expect(needsAmount("appeal")).toBe(false);
    expect(needsAmount("nonproperty")).toBe(false);
    expect(needsAmount("writ")).toBe(true);
    expect(hasSlip("writ")).toBe(false);
    expect(hasSlip("nonproperty")).toBe(true);
    expect(arbitrationKinds.map(([k]) => k)).toEqual(["claim", "order", "appeal", "cassation", "supreme", "writ", "arbitral", "nonproperty"]);
  });

  it("rejects arbitration-only kinds in a court of general jurisdiction", () => {
    expect(() => stateDuty(R, "general", "appeal", null, "person")).toThrow();
  });
});

describe("state duty, details", () => {
  it("rounds to whole rubles", () => {
    expect(stateDuty(R, "general", "claim", 100_001.5, "person").duty).toBe(4_000);
    expect(stateDuty(R, "general", "claim", 100_050, "person").duty).toBe(4_002); // 4 000 + 1.5
  });

  it("names the article and explains the formula", () => {
    const r = stateDuty(R, "general", "claim", 250_000, "person");
    expect(r.article).toBe("ст. 333.19 НК РФ");
    expect(r.formula).toContain("4 000");
    expect(r.formula).toContain("3%");
  });

  it("rejects a non-positive amount", () => {
    expect(() => stateDuty(R, "general", "claim", 0, "person")).toThrow();
  });
});

describe("state duty by rates from the server", () => {
  it("counts by the rates it is given", () => {
    const r: DutyRates = structuredClone(R);
    r.arbitration.bands[1].rate = 0.06;
    r.arbitration.orderShare = 0.4;
    r.arbitration.orderFloor = 9_000;
    r.fixed.appeal.org = 35_000;
    expect(stateDuty(r, "arbitration", "claim", 500_000, "person")).toMatchObject({ duty: 34_000, formula: "10 000 ₽ + 6% от суммы свыше 100 000 ₽" });
    expect(stateDuty(r, "arbitration", "order", 50_000, "person")).toMatchObject({ duty: 9_000, formula: "40% от пошлины за иск (10 000 ₽ (цена иска до 100 000 ₽)), но не менее 9 000 ₽" });
    expect(stateDuty(r, "arbitration", "appeal", null, "org").duty).toBe(35_000);
    expect(stateDuty(R, "arbitration", "claim", 500_000, "person").duty).toBe(30_000);
  });
  it("takes a well-formed answer of GET /duty/rates", () => {
    const a = parseRatesAnswer({ rates: R, changed: true, checkedAt: "2026-12-06T00:00:00Z", courtCalcUrl: "https://msk.arbitr.ru/process/duty/calc" });
    expect(a).toMatchObject({ changed: true, courtCalcUrl: "https://msk.arbitr.ru/process/duty/calc" });
    expect(a?.rates.arbitration.bands.at(-1)?.upTo).toBeNull();
  });
  it("refuses anything else", () => {
    const noFixed = structuredClone(R) as Partial<DutyRates>;
    delete noFixed.fixed;
    const badBand = structuredClone(R);
    (badBand.general.bands[2] as { rate: unknown }).rate = "3%";
    for (const v of [null, {}, { rates: noFixed, changed: false }, { rates: badBand, changed: false }, { rates: R, changed: "no" }, { rates: { ...R, general: { ...R.general, bands: [] } }, changed: false }]) {
      expect(parseRatesAnswer(v)).toBeNull();
    }
  });
});

describe("courtRateRows (admin: our rates next to the court's)", () => {
  const court = { arbitration: R.arbitration, fixed: R.fixed };
  it("lists the scale, the shares and the fixed sums, with no difference when equal", () => {
    const rows = courtRateRows(court, court);
    expect(rows.map((r) => r.label)).toEqual([
      "Цена иска до 100 000 ₽", "Ступень 2", "Ступень 3", "Ступень 4", "Ступень 5", "Не более",
      "Судебный приказ", "Исполнительный лист", "Апелляция: физлицо / организация", "Кассация: физлицо / организация",
      "Верховный Суд: физлицо / организация", "Неимущественный иск: физлицо / организация",
    ]);
    expect(rows[1].ours).toBe("10 000 ₽ + 5% от суммы свыше 100 000 ₽, до 1 000 000 ₽");
    expect(rows[4].ours).toBe("725 000 ₽ + 0,5% от суммы свыше 50 000 000 ₽");
    expect(rows[6].ours).toBe("50% от пошлины за иск, не менее 8 000 ₽");
    expect(rows[9].ours).toBe("20 000 ₽ / 50 000 ₽");
    expect(rows.some((r) => r.diff)).toBe(false);
  });
  it("marks what the court changed and shows a dash without a read", () => {
    const seen = structuredClone(court);
    seen.fixed.cassation.org = 60_000;
    const rows = courtRateRows(court, seen);
    expect(rows.filter((r) => r.diff).map((r) => [r.label, r.seen])).toEqual([["Кассация: физлицо / организация", "20 000 ₽ / 60 000 ₽"]]);
    expect(courtRateRows(court, null).every((r) => r.seen === "—" && !r.diff)).toBe(true);
  });
  it("lines up scales of different length", () => {
    const seen = structuredClone(court);
    seen.arbitration.bands = seen.arbitration.bands.slice(0, 4).concat([{ upTo: null, base: 725_000, over: 50_000_000, rate: 0.004 }, { upTo: null, base: 1, over: 2, rate: 0.1 }]);
    const rows = courtRateRows(court, seen);
    expect(rows.find((r) => r.label === "Ступень 6")).toMatchObject({ ours: "—", diff: true });
  });
});
