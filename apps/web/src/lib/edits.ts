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
 * removed, and clauses added after it move up to its place; a changed clause
 * gets its template text back.
 */
export function undoBlock(e: Edits, id: string): Edits {
  const gone = (e.inserted ?? []).find((b) => b.id === id);
  const inserted = (e.inserted ?? []).filter((b) => b.id !== id).map((b) => (gone && b.after === id ? { ...b, after: gone.after } : b));
  const replaced = { ...(e.replaced ?? {}) };
  delete replaced[id];
  return { replaced, inserted, deleted: [...(e.deleted ?? [])] };
}
