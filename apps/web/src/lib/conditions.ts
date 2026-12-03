// «Ваши условия» without the AI: the person's terms become one clause of the
// contract, placed before the signatures, through the same document edits the
// AI editor uses (so the server bounds and renders it like any insert).
import { applyOp } from "./edits";
import type { Edits, RenderedDoc } from "./template";

export const CONDITIONS_ID = "user-conditions";
export const CONDITIONS_MAX = 400;

/** The block the conditions clause goes after: the last clause before the
 * signature columns (or of the document), else the last block. */
export function conditionsAnchor(doc: RenderedDoc): string | null {
  const blocks = doc.blocks.filter((b) => b.id !== CONDITIONS_ID);
  const sign = blocks.findIndex((b) => b.style === "cols");
  const before = sign >= 0 ? blocks.slice(0, sign) : blocks;
  for (let i = before.length - 1; i >= 0; i--) if (before[i].style === "clause" || before[i].style === "para") return before[i].id;
  return blocks.at(-1)?.id ?? null;
}

/** The edits with the conditions clause added or updated; null when there is
 * nothing to add. */
export function conditionsEdit(doc: RenderedDoc, edits: Edits, text: string): Edits | null {
  const terms = text.trim().slice(0, CONDITIONS_MAX);
  const after = conditionsAnchor(doc);
  if (!terms || !after) return null;
  const end = /[.!?…]$/.test(terms) ? "" : ".";
  return applyOp(edits, { op: "insert", id: CONDITIONS_ID, after, style: "clause", text: `Стороны также договорились о следующем: ${terms}${end}` });
}
