/**
 * Hand-off of the user's story from the AI chat to the constructor of the
 * suggested document. The text stays in this browser tab (sessionStorage):
 * never in the address, so personal data does not end up in URLs or logs.
 */
import type { ChatMessage } from "./ai";
import type { Data, Template } from "./template";

const KEY = "ai-handoff";
const MAX = 2000;
const TTL = 3600_000;

/** The user's own messages, newest last, cut to what the API accepts. */
export function handoffText(messages: ChatMessage[]): string {
  return messages
    .filter((m) => m.role === "user")
    .map((m) => m.content.trim())
    .filter(Boolean)
    .join("\n")
    .slice(-MAX);
}

type Stored = Record<string, { text: string; at: number }>;

function read(): Stored {
  try {
    return JSON.parse(sessionStorage.getItem(KEY) ?? "{}") as Stored;
  } catch {
    return {};
  }
}

function write(v: Stored) {
  try {
    if (Object.keys(v).length) sessionStorage.setItem(KEY, JSON.stringify(v));
    else sessionStorage.removeItem(KEY);
  } catch {
    // storage blocked: the constructor simply opens without the offer
  }
}

/** Keeps the story for a suggested document (one per document). */
export function saveHandoff(slug: string, text: string) {
  if (!text) return;
  write({ ...read(), [slug]: { text, at: Date.now() } });
}

/** The story for this document, if fresh; it stays until cleared, so a
 *  reload still offers it. */
export function peekHandoff(slug: string): string | null {
  const h = read()[slug];
  if (!h?.text || !h.at || Date.now() - h.at > TTL) return null;
  return h.text;
}

/** Forgets the story once the user filled the questionnaire or declined. */
export function clearHandoff(slug: string) {
  const all = read();
  delete all[slug];
  write(all);
}

/** Puts AI values into empty fields and fields still at their default. */
export function mergePrefill(t: Template, data: Data, values: Data): { data: Data; filled: string[] } {
  const out: Data = { ...data };
  const filled: string[] = [];
  for (const s of t.steps)
    for (const f of s.fields) {
      if (!(f.id in values)) continue;
      const cur = data[f.id];
      const empty = cur === undefined || cur === "" || cur === null || (f.default !== undefined && cur === f.default);
      if (empty && values[f.id] !== cur) {
        out[f.id] = values[f.id];
        filled.push(f.id);
      }
    }
  return { data: out, filled };
}
