import type { EditOp } from "./edits";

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

const maxSize = 10 * 1024 * 1024;

/** Client-side check before upload (the server checks the content again). */
export function checkFileError(file: { name: string; size: number }): string | null {
  if (!/\.(docx|pdf|txt)$/i.test(file.name)) return "Поддерживаются DOCX, PDF и TXT";
  if (file.size === 0) return "Файл пустой";
  if (file.size > maxSize) return "Файл больше 10 МБ";
  return null;
}
