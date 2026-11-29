import type { EditOp } from "./edits";
import type { Edits } from "./template";

export type Severity = "high" | "medium" | "low";

/** One risk found by the contract check (see ai.Finding on the server). */
export type Finding = {
  block: string;
  risk: string;
  severity: Severity;
  suggestion: string;
  op: "replace" | "insert" | "delete" | "none";
  text?: string;
  norm?: string;
  verified?: boolean;
  /** Every article the finding mentions, checked against the norms base. */
  citations?: { ref: string; title: string; verified: boolean }[];
};

export type Decision = "accepted" | "rejected";

const labels: Record<Severity, string> = { high: "Высокий", medium: "Средний", low: "Низкий" };

export function severityLabel(s: Severity): string {
  return labels[s] ?? "Средний";
}

/** The edit a finding proposes, or null for advice without a text change. */
export function findingToOp(f: Finding, index: number): EditOp | null {
  switch (f.op) {
    case "replace":
      return { op: "replace", id: f.block, text: f.text ?? "" };
    case "insert":
      return { op: "insert", id: `chk-${index}`, after: f.block, text: f.text ?? "", style: "para" };
    case "delete":
      return { op: "delete", id: f.block };
    default:
      return null;
  }
}

/** Undoes an accepted finding's edit (the paragraph returns to the original). */
export function revertOp(e: Edits, op: EditOp): Edits {
  const replaced = { ...(e.replaced ?? {}) };
  let inserted = [...(e.inserted ?? [])];
  let deleted = [...(e.deleted ?? [])];
  if (op.op === "replace") delete replaced[op.id];
  if (op.op === "insert") inserted = inserted.filter((b) => b.id !== op.id);
  if (op.op === "delete") deleted = deleted.filter((id) => id !== op.id);
  return { replaced, inserted, deleted };
}

/**
 * Findings that can no longer be accepted: another accepted finding already
 * rewrote or deleted the same paragraph (accepting both would silently undo
 * the first one). Inserts after a paragraph never conflict.
 */
export function blockedFindings(findings: Finding[], decisions: Record<string, Decision>): Set<number> {
  const changed = new Set<string>();
  findings.forEach((f, i) => {
    if (decisions[String(i)] === "accepted" && (f.op === "replace" || f.op === "delete")) changed.add(f.block);
  });
  const blocked = new Set<number>();
  findings.forEach((f, i) => {
    if (!decisions[String(i)] && (f.op === "replace" || f.op === "delete") && changed.has(f.block)) blocked.add(i);
  });
  return blocked;
}

const maxSize = 10 * 1024 * 1024;

/** Client-side check before upload (the server checks the content again). */
export function checkFileError(file: { name: string; size: number }): string | null {
  if (!/\.(docx|pdf|txt)$/i.test(file.name)) return "Поддерживаются DOCX, PDF и TXT";
  if (file.size === 0) return "Файл пустой";
  if (file.size > maxSize) return "Файл больше 10 МБ";
  return null;
}
