import { describe, expect, it } from "vitest";
import { undoBlock } from "./edits";

// Client's edits of 05.12: a clause added to the contract (own conditions or
// an accepted AI insert) can be removed, and a changed clause gets its
// template text back.
describe("undoBlock", () => {
  const e = {
    replaced: { "pay-1": "Оклад 100 000 ₽.", "pay-2": "Аванс." },
    inserted: [
      { id: "user-conditions", after: "pay-2", style: "clause", text: "Предоплата 30%." },
      { id: "ai-1", after: "user-conditions", style: "clause", text: "Ещё пункт." },
    ],
    deleted: ["old-1"],
  };

  it("removes an added clause and keeps the clauses added after it in place", () => {
    const got = undoBlock(e, "user-conditions");
    expect(got.inserted).toEqual([{ id: "ai-1", after: "pay-2", style: "clause", text: "Ещё пункт." }]);
    expect(got.replaced).toEqual(e.replaced);
    expect(got.deleted).toEqual(["old-1"]);
  });

  it("returns a changed clause to the template text", () => {
    const got = undoBlock(e, "pay-1");
    expect(got.replaced).toEqual({ "pay-2": "Аванс." });
    expect(got.inserted).toEqual(e.inserted);
  });

  it("leaves edits alone for an untouched clause and does not mutate the input", () => {
    const before = JSON.stringify(e);
    expect(undoBlock(e, "pay-3")).toEqual(e);
    expect(JSON.stringify(e)).toBe(before);
  });
});
