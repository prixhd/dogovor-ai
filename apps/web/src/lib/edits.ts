import type { Edits } from "./template";

export type EditOp = { op: "replace" | "insert" | "delete"; id: string; after?: string; text?: string; reason?: string; style?: string };

/** Applies an accepted AI operation to the document edits (pure). */
export function applyOp(e: Edits, op: EditOp): Edits {
  const inserted = [...(e.inserted ?? [])];
  const replaced = { ...(e.replaced ?? {}) };
  const deleted = [...(e.deleted ?? [])];
  const insIdx = inserted.findIndex((b) => b.id === op.id);
  switch (op.op) {
    case "replace":
      if (insIdx >= 0) inserted[insIdx] = { ...inserted[insIdx], text: op.text ?? "" };
      else replaced[op.id] = op.text ?? "";
      break;
    case "insert": {
      // Idempotent: accepting the same insert again updates it, never duplicates.
      const block = { id: op.id, after: op.after ?? "", style: op.style ?? "clause", text: op.text ?? "" };
      if (insIdx >= 0) inserted[insIdx] = block;
      else inserted.push(block);
      break;
    }
    case "delete":
      if (insIdx >= 0) inserted.splice(insIdx, 1);
      else if (!deleted.includes(op.id)) deleted.push(op.id);
      break;
  }
  return { replaced, inserted, deleted };
}

/**
 * Undoes the person's change to one clause (pure): an added clause is
 * removed, and the clauses added after it take its place (in the list too,
 * since the renderer places clauses with the same anchor in list order); a
 * changed clause gets its template text back.
 */
export function undoBlock(e: Edits, id: string): Edits {
  const list = e.inserted ?? [];
  const gone = list.find((b) => b.id === id);
  const children = gone ? list.filter((b) => b.after === id).map((b) => ({ ...b, after: gone.after })) : [];
  const inserted = list.flatMap((b) => (b.id === id ? children : gone && b.after === id ? [] : [b]));
  const replaced = { ...(e.replaced ?? {}) };
  delete replaced[id];
  return { replaced, inserted, deleted: [...(e.deleted ?? [])] };
}

/** What became of an accepted AI operation: still in the document as the AI
 *  wrote it, rewritten by the person, or undone (the clause removed or its
 *  template text put back). */
export type AcceptedState = "applied" | "changed" | "undone";

export function acceptedState(e: Edits, op: EditOp): AcceptedState {
  if (op.op === "delete") return "applied"; // a deleted clause is not shown, so it cannot be undone
  const ins = (e.inserted ?? []).find((b) => b.id === op.id);
  const now = ins ? ins.text : op.op === "replace" ? (e.replaced ?? {})[op.id] : undefined;
  if (now === undefined) return "undone";
  return now.trim() === (op.text ?? "").trim() ? "applied" : "changed";
}

/** Pending inserts anchored to a clause that was removed between prev and
 *  next move to its anchor, so accepting them still shows them (pure). */
export function retarget<P extends EditOp & { status: string }>(ps: P[], prev: Edits, next: Edits): P[] {
  const kept = new Set((next.inserted ?? []).map((b) => b.id));
  const moved = new Map((prev.inserted ?? []).filter((b) => !kept.has(b.id)).map((b) => [b.id, b.after]));
  if (moved.size === 0) return ps;
  return ps.map((p) => {
    if (p.status !== "pending" || p.op !== "insert" || !p.after) return p;
    let after = p.after;
    const seen = new Set<string>(); // a broken saved document may hold a cycle
    while (moved.has(after) && !seen.has(after)) {
      seen.add(after);
      after = moved.get(after)!;
    }
    return after === p.after ? p : { ...p, after };
  });
}
