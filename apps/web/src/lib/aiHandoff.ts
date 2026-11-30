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

export function saveHandoff(slug: string, text: string) {
  try {
    sessionStorage.setItem(KEY, JSON.stringify({ slug, text, at: Date.now() }));
  } catch {
    // storage blocked: the constructor simply opens without the offer
  }
}

/** The story for this document, once: it is removed when taken. */
export function takeHandoff(slug: string): string | null {
  try {
    const raw = sessionStorage.getItem(KEY);
    if (!raw) return null;
    const h = JSON.parse(raw) as { slug?: string; text?: string; at?: number };
    if (h.slug !== slug) return null;
    sessionStorage.removeItem(KEY);
    if (!h.text || !h.at || Date.now() - h.at > TTL) return null;
    return h.text;
  } catch {
    return null;
  }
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
