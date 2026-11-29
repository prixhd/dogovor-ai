/**
 * Splits a template YAML source into the description (edited in a form)
 * and the template text (roles, steps, body; edited in the code editor).
 * The server always receives one YAML document built by joinSource.
 */
import { parse } from "yaml";

export type TemplateMeta = {
  slug: string;
  title: string;
  category: string;
  description: string;
  keywords: string[];
  minutes: number;
  order: number;
};

const metaKeys = new Set(["slug", "version", "order", "title", "category", "description", "status", "reviewed_at", "minutes", "keywords"]);
const topKeyRe = /^([A-Za-z_][\w]*):/;

const emptyMeta: TemplateMeta = { slug: "", title: "", category: "", description: "", keywords: [], minutes: 0, order: 0 };

export function splitSource(src: string): { meta: TemplateMeta; body: string; metaError?: string } {
  const lines = src.replace(/\r\n/g, "\n").split("\n");
  const metaLines: string[] = [];
  const bodyLines: string[] = [];
  let inMeta = false;
  for (const line of lines) {
    const m = line.match(topKeyRe);
    if (m) inMeta = metaKeys.has(m[1]);
    // Comments always stay in the text so the editor never drops them.
    (inMeta && !/^#/.test(line) ? metaLines : bodyLines).push(line);
  }
  let raw: Record<string, unknown> = {};
  try {
    raw = (parse(metaLines.join("\n")) as Record<string, unknown>) ?? {};
  } catch (e) {
    // Keep everything in the text; the server diagnostics point at the problem.
    return { meta: { ...emptyMeta }, body: src.replace(/\s*$/, "") + "\n", metaError: e instanceof Error ? e.message : String(e) };
  }
  const str = (v: unknown) => (typeof v === "string" ? v.trim() : v === undefined || v === null ? "" : String(v));
  const num = (v: unknown) => (typeof v === "number" ? v : Number(v) || 0);
  const meta: TemplateMeta = {
    slug: str(raw.slug),
    title: str(raw.title),
    category: str(raw.category),
    description: str(raw.description),
    keywords: Array.isArray(raw.keywords) ? raw.keywords.map((k) => String(k)) : [],
    minutes: num(raw.minutes),
    order: num(raw.order),
  };
  const body = bodyLines.join("\n").replace(/^\s*\n/, "").replace(/\s*$/, "") + "\n";
  return { meta, body };
}

export function joinSource(meta: TemplateMeta, body: string): string {
  const q = (s: string) => JSON.stringify(s);
  return [
    `slug: ${meta.slug}`,
    "version: 1",
    `order: ${meta.order || 0}`,
    `title: ${q(meta.title)}`,
    `category: ${meta.category}`,
    `description: ${q(meta.description)}`,
    "status: draft",
    `minutes: ${meta.minutes || 0}`,
    `keywords: ${JSON.stringify(meta.keywords)}`,
    "",
    body.replace(/\s*$/, ""),
    "",
  ].join("\n");
}

export function insertAt(text: string, pos: number, snippet: string): { text: string; cursor: number } {
  const p = Math.max(0, Math.min(pos, text.length));
  return { text: text.slice(0, p) + snippet + text.slice(p), cursor: p + snippet.length };
}

export const fieldSnippet = (id: string) => `{{${id}}}`;
export const conditionSnippet = (id: string) => `{{#if ${id}}}текст{{/if}}`;
export const clauseSnippet = (n: number) => `  - { id: clause-${n}, style: clause, text: "Текст нового пункта" }`;
export const clauseSnippetFor = (id: string) => `  - { id: ${id}, style: clause, text: "Текст нового пункта" }`;

/** Field ids declared under `steps:` (step ids themselves are skipped). */
export function declaredFields(body: string): string[] {
  const out: string[] = [];
  let inSteps = false;
  for (const line of body.split("\n")) {
    const top = line.match(topKeyRe);
    if (top) inSteps = top[1] === "steps";
    if (!inSteps || /^ {2}- id:/.test(line)) continue;
    for (const m of line.matchAll(/(?:\{\s*|-\s+)id:\s*([A-Za-z0-9_.]+)/g)) out.push(m[1]);
  }
  return [...new Set(out)];
}

/** Lines joinSource writes before the template text (description + blank). */
export const BODY_LINE_OFFSET = 10;

/** Converts a line of the joined source to a line of the text editor (0 = description). */
export function toEditorLine(sourceLine: number): number {
  return sourceLine > BODY_LINE_OFFSET ? sourceLine - BODY_LINE_OFFSET : 0;
}

/** Next free "clause-N" id in the text. */
export function nextClauseId(body: string): string {
  let max = 0;
  for (const m of body.matchAll(/id:\s*clause-(\d+)/g)) max = Math.max(max, Number(m[1]));
  return `clause-${max + 1}`;
}

/**
 * 1-based line after which a new clause goes: after the cursor line when the
 * cursor is inside `body:`, otherwise after the last line (body is last).
 */
export function clauseInsertLine(body: string, cursorLine: number): number {
  const lines = body.replace(/\n$/, "").split("\n");
  const bodyStart = lines.findIndex((l) => /^body:/.test(l)) + 1;
  return bodyStart > 0 && cursorLine > bodyStart ? Math.min(cursorLine, lines.length) : lines.length;
}

/**
 * Adds `hint: "…"` to a one-line body item ("- { id: …, style: …, … }").
 * Returns null for lines that are not body items or already have a hint.
 */
export function addHintToLine(line: string): string | null {
  const m = line.match(/^(\s*-\s*\{.*\bstyle:\s*[a-z]+.*?)\s*\}(\s*#.*)?$/);
  if (!m || /\bhint:/.test(line)) return null;
  return `${m[1]}, hint: "Пояснение для пользователя" }${m[2] ?? ""}`;
}
