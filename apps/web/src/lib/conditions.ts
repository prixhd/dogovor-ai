// «Ваши условия» without the AI: the person's terms become one clause of the
// contract, placed before the signatures, through the same document edits the
// AI editor uses (so the server bounds and renders it like any insert).
import { applyOp } from "./edits";
import type { Edits, RenderedDoc } from "./template";

export const CONDITIONS_ID = "user-conditions";
export const CONDITIONS_MAX = 400;

/** The block the conditions clause goes after: the last template clause
 * before the signature columns. Only template blocks count, never inserted
 * ones (an AI insert may itself hang after the conditions, or be deleted
 * later, and the clause would vanish with it). Null for documents without
 * signature columns: a power of attorney or a claim has no «стороны». */
export function conditionsAnchor(doc: RenderedDoc): string | null {
  const blocks = doc.blocks.filter((b) => !b.inserted);
  const sign = blocks.findIndex((b) => b.style === "cols");
  if (sign < 0) return null;
  for (let i = sign - 1; i >= 0; i--) if (blocks[i].style === "clause" || blocks[i].style === "para") return blocks[i].id;
  return null;
}

/** Whether the document takes a conditions clause without the AI. */
export const takesConditions = (doc: RenderedDoc | null) => !!doc && conditionsAnchor(doc) !== null;

/** The edits with the conditions clause added or updated; null when there is
 * nothing to add. */
export function conditionsEdit(doc: RenderedDoc, edits: Edits, text: string): Edits | null {
  const terms = text.trim().slice(0, CONDITIONS_MAX);
  const after = conditionsAnchor(doc);
  if (!terms || !after) return null;
  const end = /[.!?…]$/.test(terms) ? "" : ".";
  return applyOp(edits, { op: "insert", id: CONDITIONS_ID, after, style: "clause", text: `Стороны также договорились о следующем: ${terms}${end}` });
}
