// @vitest-environment jsdom
import { act, renderHook } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { Edits } from "@/lib/template";
import { highlightOf, useProposals, type Proposal } from "./useProposals";

const ins = (id: string, after: string, status: Proposal["status"] = "pending"): Proposal => ({ op: "insert", id, after, text: "т", status });

// Review 08.12 (rerender-derived-state-no-effect): highlight and retargeting
// are worked out while rendering, not in effects that render twice.
describe("highlightOf", () => {
  it("marks pending proposals only", () => {
    const ps: Proposal[] = [
      { op: "replace", id: "a", text: "т", status: "pending" },
      { op: "delete", id: "b", status: "pending" },
      ins("n1", "c"),
      { op: "replace", id: "d", text: "т", status: "accepted" },
    ];
    expect(highlightOf(ps)).toEqual({ a: "change", b: "remove", c: "add" });
  });
});

describe("useProposals", () => {
  it("retargets pending inserts in the same render the edits change", () => {
    const prev: Edits = { inserted: [{ id: "x1", after: "p2", style: "p", text: "т" }] };
    const { result, rerender } = renderHook(({ edits }) => useProposals(edits), { initialProps: { edits: prev } });
    act(() => result.current.setProposals([ins("n1", "x1")]));
    expect(result.current.highlight).toEqual({ x1: "add" });
    rerender({ edits: {} });
    expect(result.current.proposals[0].after).toBe("p2");
    expect(result.current.highlight).toEqual({ p2: "add" });
  });

  it("keeps the same highlight object while proposals stay", () => {
    const { result, rerender } = renderHook(({ edits }) => useProposals(edits), { initialProps: { edits: {} as Edits } });
    const first = result.current.highlight;
    rerender({ edits: {} as Edits });
    expect(result.current.highlight).toBe(first);
  });
});
