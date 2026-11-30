/**
 * Sends site errors (browser, error page) to our API, which cleans them and
 * forwards them to GlitchTip. Never throws: reporting must not break a page
 * that is already failing.
 */

export type ErrorSource = "browser" | "render";
export type ErrorReport = { source: ErrorSource; message: string; stack: string; path: string };

const MAX_MESSAGE = 1000;
const MAX_STACK = 4000;
const MAX_PER_WINDOW = 10;
const WINDOW_MS = 10 * 60 * 1000;

const cut = (s: string, n: number) => (s.length > n ? s.slice(0, n) : s);

/** Builds a report from anything thrown; the path loses its query and hash. */
export function buildReport(source: ErrorSource, err: unknown, path: string): ErrorReport {
  let message = "Неизвестная ошибка";
  let stack = "";
  if (err instanceof Error) {
    message = err.message || err.name;
    stack = err.stack ?? "";
    // Next.js gives server errors a digest: it links this report to the
    // render report the server sent.
    const digest = (err as Error & { digest?: unknown }).digest;
    if (typeof digest === "string" && digest) message += ` (digest ${digest})`;
  } else if (err !== null && err !== undefined) {
    message = String(err);
  }
  return { source, message: cut(message, MAX_MESSAGE), stack: cut(stack, MAX_STACK), path: path.split(/[?#]/)[0] || "/" };
}

/** Errors that are not ours: extensions, a known harmless browser warning, opaque cross-site errors. */
export function isNoise(err: unknown): boolean {
  const text = err instanceof Error ? `${err.message}\n${err.stack ?? ""}` : String(err);
  return /(chrome|moz|safari(-web)?)-extension:\/\//.test(text) || /ResizeObserver loop/.test(text) || text.trim() === "Script error.";
}

let sent = new Set<string>();
let windowStart = 0;

/** Test helper: forget what this page already reported. */
export function resetReportsForTest() {
  sent = new Set();
  windowStart = 0;
}

/** Reports each distinct error once per 10 minutes; at most 10 reports in that time. */
export function reportError(source: ErrorSource, err: unknown, path: string) {
  try {
    if (isNoise(err)) return;
    const now = Date.now();
    if (now - windowStart > WINDOW_MS) {
      windowStart = now;
      sent = new Set();
    }
    const report = buildReport(source, err, path);
    const key = `${report.source}|${report.message}`;
    if (sent.has(key) || sent.size >= MAX_PER_WINDOW) return;
    sent.add(key);
    void fetch("/api/client-errors", {
      method: "POST",
      keepalive: true, // still sent when the page is closing
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(report),
    }).catch(() => {});
  } catch {
    // reporting is best effort
  }
}
