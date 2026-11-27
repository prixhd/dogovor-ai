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

export function splitSource(src: string): { meta: TemplateMeta; body: string } {
  const lines = src.replace(/\r\n/g, "\n").split("\n");
  const metaLines: string[] = [];
  const bodyLines: string[] = [];
  let inMeta = false;
  for (const line of lines) {
    const m = line.match(topKeyRe);
    if (m) inMeta = metaKeys.has(m[1]);
    (inMeta ? metaLines : bodyLines).push(line);
  }
  let raw: Record<string, unknown> = {};
  try {
    raw = (parse(metaLines.join("\n")) as Record<string, unknown>) ?? {};
  } catch {
    raw = {};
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
