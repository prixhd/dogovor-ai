/**
 * Sends site errors (browser, error page) to our API, which cleans them and
 * forwards them to GlitchTip. Never throws: reporting must not break a page
 * that is already failing.
 */

export type ErrorSource = "browser" | "render";
export type ErrorReport = { source: ErrorSource; message: string; stack: string; path: string };

const MAX_MESSAGE = 1000;
const MAX_STACK = 4000;
const MAX_PER_PAGE = 10;

const cut = (s: string, n: number) => (s.length > n ? s.slice(0, n) : s);

/** Builds a report from anything thrown; the path loses its query and hash. */
export function buildReport(source: ErrorSource, err: unknown, path: string): ErrorReport {
  let message = "Неизвестная ошибка";
  let stack = "";
  if (err instanceof Error) {
    message = err.message || err.name;
    stack = err.stack ?? "";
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

/** Test helper: forget what this page already reported. */
export function resetReportsForTest() {
  sent = new Set();
}

/** Reports an error once per page load; at most MAX_PER_PAGE reports. */
export function reportError(source: ErrorSource, err: unknown, path: string) {
  try {
    if (isNoise(err)) return;
    const report = buildReport(source, err, path);
    const key = `${report.source}|${report.message}`;
    if (sent.has(key) || sent.size >= MAX_PER_PAGE) return;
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
