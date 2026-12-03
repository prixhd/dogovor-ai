import { describe, expect, it } from "vitest";
import { CONDITIONS_ID, conditionsAnchor, conditionsEdit } from "./conditions";
import type { RenderedDoc } from "./template";

const doc: RenderedDoc = {
  title: "Договор",
  blocks: [
    { id: "h-1", style: "heading" },
    { id: "c-1", style: "clause" },
    { id: "h-final", style: "heading" },
    { id: "final-1", style: "clause" },
    { id: "h-sign", style: "heading" },
    { id: "sign", style: "cols" },
  ],
};

describe("conditionsAnchor", () => {
  it("puts the conditions after the last clause before the signatures", () => {
    expect(conditionsAnchor(doc)).toBe("final-1");
  });

  it("skips its own inserted block when it is already in the document", () => {
    const withOwn: RenderedDoc = { ...doc, blocks: [...doc.blocks.slice(0, 4), { id: CONDITIONS_ID, style: "clause", inserted: true }, ...doc.blocks.slice(4)] };
    expect(conditionsAnchor(withOwn)).toBe("final-1");
  });

  it("uses the last clause when there are no signature columns", () => {
    expect(conditionsAnchor({ title: "", blocks: [{ id: "a", style: "para" }, { id: "b", style: "clause" }, { id: "h", style: "heading" }] })).toBe("b");
  });

  it("falls back to the last block, and to nothing for an empty document", () => {
    expect(conditionsAnchor({ title: "", blocks: [{ id: "h", style: "heading" }] })).toBe("h");
    expect(conditionsAnchor({ title: "", blocks: [] })).toBeNull();
  });
});

describe("conditionsEdit", () => {
  it("adds the conditions as a clause, keeping other edits", () => {
    const e = conditionsEdit(doc, { replaced: { "c-1": "X" } }, "  предоплата 30%  ");
    expect(e?.replaced).toEqual({ "c-1": "X" });
    expect(e?.inserted).toEqual([{ id: CONDITIONS_ID, after: "final-1", style: "clause", text: "Стороны также договорились о следующем: предоплата 30%." }]);
  });

  it("replaces the earlier conditions instead of adding a second clause", () => {
    const once = conditionsEdit(doc, {}, "предоплата 30%")!;
    const twice = conditionsEdit(doc, once, "предоплата 50%!")!;
    expect(twice.inserted).toHaveLength(1);
    expect(twice.inserted?.[0].text).toBe("Стороны также договорились о следующем: предоплата 50%!");
  });

  it("returns nothing for blank text or a document without blocks", () => {
    expect(conditionsEdit(doc, {}, "   ")).toBeNull();
    expect(conditionsEdit({ title: "", blocks: [] }, {}, "x")).toBeNull();
  });
});
