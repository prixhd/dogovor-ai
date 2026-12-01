// A question or story typed on the home page goes to the AI section through
// sessionStorage, not the address: it may hold names and sums, which must not
// land in the browser history or server logs.

const KEY = "ai-question";
const TTL = 10 * 60 * 1000;

export function passQuestion(text: string): void {
  const t = text.trim().slice(0, 1000);
  try {
    if (t) sessionStorage.setItem(KEY, JSON.stringify({ t, at: Date.now() }));
    else sessionStorage.removeItem(KEY);
  } catch {
    /* storage blocked: the AI page simply opens empty */
  }
}

/** The handed question, once; "" when there is none or it is stale. */
export function takeQuestion(): string {
  try {
    const raw = sessionStorage.getItem(KEY);
    sessionStorage.removeItem(KEY);
    if (!raw) return "";
    const v = JSON.parse(raw) as { t?: unknown; at?: unknown };
    if (typeof v.t !== "string" || typeof v.at !== "number" || Date.now() - v.at > TTL) return "";
    return v.t;
  } catch {
    return "";
  }
}
