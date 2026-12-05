import { describe, expect, it } from "vitest";
import { retarget, stillApplied, undoBlock, type EditOp } from "./edits";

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

// The renderer places clauses added after the same clause in list order, so
// a removed clause's own additions take its place in the list.
describe("undoBlock keeps the order", () => {
  it("puts the removed clause's additions where it was", () => {
    const e = {
      inserted: [
        { id: "a", after: "x", style: "clause", text: "A" },
        { id: "c", after: "x", style: "clause", text: "C" },
        { id: "b", after: "a", style: "clause", text: "B" },
      ],
    };
    // Shown as A, B, C; without A: B, C.
    expect(undoBlock(e, "a").inserted!.map((b) => `${b.id}<${b.after}`)).toEqual(["b<x", "c<x"]);
  });
});

// The AI panel tells an accepted proposal the person undid since.
describe("stillApplied", () => {
  const e = { replaced: { p1: "Новый текст" }, inserted: [{ id: "ai-1", after: "p2", style: "clause", text: "Вставка" }], deleted: ["p3"] };
  const op = (o: Partial<EditOp>) => ({ op: "replace", id: "p1", ...o }) as EditOp;
  it("sees what is in the document", () => {
    expect(stillApplied(e, op({}))).toBe(true);
    expect(stillApplied(e, op({ op: "insert", id: "ai-1", after: "p2" }))).toBe(true);
    expect(stillApplied(e, op({ op: "delete", id: "p3" }))).toBe(true);
  });
  it("sees an undone change", () => {
    expect(stillApplied(undoBlock(e, "p1"), op({}))).toBe(false);
    expect(stillApplied(undoBlock(e, "ai-1"), op({ op: "insert", id: "ai-1", after: "p2" }))).toBe(false);
    expect(stillApplied(undoBlock(e, "ai-1"), op({ op: "replace", id: "ai-1" }))).toBe(false);
  });
});

// A pending insert "after" a clause the person removed goes to its place,
// so accepting it still shows it.
describe("retarget", () => {
  it("moves pending inserts after a removed clause to its place", () => {
    const prev = { inserted: [{ id: "user-conditions", after: "pay-2", style: "clause", text: "x" }] };
    const next = undoBlock(prev, "user-conditions");
    const ps = [
      { op: "insert", id: "ai-2", after: "user-conditions", status: "pending" },
      { op: "insert", id: "ai-3", after: "pay-1", status: "pending" },
      { op: "insert", id: "ai-4", after: "user-conditions", status: "accepted" },
    ] as (EditOp & { status: string })[];
    expect(retarget(ps, prev, next).map((p) => p.after)).toEqual(["pay-2", "pay-1", "user-conditions"]);
  });
});

// A broken saved document may hold inserts that point at each other; undoing
// both must not hang the tab.
describe("retarget on a cycle", () => {
  it("stops instead of looping forever", () => {
    const prev = {
      inserted: [
        { id: "a", after: "b", style: "clause", text: "A" },
        { id: "b", after: "a", style: "clause", text: "B" },
      ],
    };
    const next = { inserted: [] };
    const ps = [{ op: "insert", id: "ai-1", after: "a", status: "pending" }] as (EditOp & { status: string })[];
    const got = retarget(ps, prev, next);
    expect(got).toHaveLength(1);
    expect(["a", "b"]).toContain(got[0].after);
  });
});
