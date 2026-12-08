"use client";

import { useMemo, useState } from "react";
import { retarget, type EditOp } from "@/lib/edits";
import type { Edits } from "@/lib/template";

export type Proposal = EditOp & { status: "pending" | "accepted" | "rejected" };
export type Highlight = Record<string, "add" | "change" | "remove">;

/** Clauses the pending AI proposals touch, for the sheet (pure). */
export function highlightOf(ps: Proposal[]): Highlight {
  const h: Highlight = {};
  for (const p of ps) {
    if (p.status !== "pending") continue;
    if (p.op === "replace") h[p.id] = "change";
    if (p.op === "delete") h[p.id] = "remove";
    if (p.op === "insert" && p.after) h[p.after] = h[p.after] ?? "add";
  }
  return h;
}

/**
 * The AI editor's proposals, kept by the page that shows the sheet so it can
 * derive the highlight while rendering (review 08.12: no effects that render
 * twice). When the person removes an added clause, pending inserts anchored
 * to it move to its place in the same render.
 */
export function useProposals(edits: Edits) {
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [prevEdits, setPrevEdits] = useState(edits);
  if (edits !== prevEdits) {
    setPrevEdits(edits);
    setProposals((ps) => retarget(ps, prevEdits, edits));
  }
  const highlight = useMemo(() => highlightOf(proposals), [proposals]);
  return { proposals, setProposals, highlight };
}
