import { afterEach, describe, expect, it, vi } from "vitest";
import { compareRows, defaultLimits, fetchLimits, parseLimits, plans, questions } from "./tariffs";

describe("questions", () => {
  it("declines the word by the number", () => {
    const cases: [number, string][] = [[1, "1 вопрос"], [2, "2 вопроса"], [5, "5 вопросов"], [11, "11 вопросов"], [14, "14 вопросов"], [21, "21 вопрос"], [22, "22 вопроса"], [25, "25 вопросов"], [111, "111 вопросов"]];
    for (const [n, want] of cases) expect(questions(n)).toBe(want);
  });
});

describe("plans", () => {
  const list = plans({ guest: 5, user: 30, unverified: 10, checkCost: 5 });
  it("has three tariffs, only the free one works today", () => {
    expect(list.map((p) => p.id)).toEqual(["free", "standard", "business"]);
    expect(list.map((p) => p.soon)).toEqual([false, true, true]);
    expect(list[0].price).toBe("0 ₽");
    expect(list[1].price).toBe("Цена уточняется");
  });
  it("puts the server limits into the free tariff", () => {
    const text = list[0].features.join(" ");
    expect(text).toContain("гостю 5 вопросов в день");
    expect(text).toContain("после входа 10 вопросов в день, с подтверждённой почтой 30 вопросов в день");
  });
  it("names one signed-in limit when confirming the address adds nothing", () => {
    const text = plans({ guest: 5, user: 30, unverified: 30, checkCost: 5 })[0].features.join(" ");
    expect(text).toContain("после входа 30 вопросов в день");
    expect(text).not.toContain("подтверждённой");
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
    expect(rows.map((r) => r.values[0]).join(" ")).toContain("10 после входа, 30 с подтверждённой почтой");
  });
});

describe("parseLimits", () => {
  it("accepts positive integers only", () => {
    expect(parseLimits({ guest: 3, user: 10, unverified: 4, checkCost: 5 })).toEqual({ guest: 3, user: 10, unverified: 4, checkCost: 5 });
    // An API from before 08.12 has no unverified limit: it equals the user limit.
    expect(parseLimits({ guest: 3, user: 10, checkCost: 5 })).toEqual({ guest: 3, user: 10, unverified: 10, checkCost: 5 });
    expect(parseLimits({ guest: "x", user: -1 })).toBeNull();
    expect(parseLimits(null)).toBeNull();
  });
});

describe("fetchLimits", () => {
  const ok = { guest: 7, user: 40, unverified: 10, checkCost: 5 };
  afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

  it("reads the limits from the API without a fetch-level cache (the page is cached)", async () => {
    const f = vi.fn<typeof fetch>(async () => new Response(JSON.stringify(ok)));
    vi.stubGlobal("fetch", f);
    expect(await fetchLimits()).toEqual({ limits: parseLimits(ok), exact: true });
    const init = f.mock.calls[0][1] as RequestInit & { next?: unknown };
    expect(init.cache).toBeUndefined();
    expect(init.next).toBeUndefined();
  });

  it("throws at runtime so the last good page stays", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("fetch failed"); }));
    await expect(fetchLimits()).rejects.toThrow();
  });

  it("falls back to the usual values during next build", async () => {
    vi.stubEnv("NEXT_PHASE", "phase-production-build");
    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("fetch failed"); }));
    expect(await fetchLimits()).toEqual({ limits: defaultLimits, exact: false });
  });
});
