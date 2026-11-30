/**
 * Errors while rendering pages on the Next.js server go to the API, which
 * cleans them and forwards them to GlitchTip. The route template
 * (/d/[id]) is sent, not the real address. Never throws.
 */
export function onRequestError(err: unknown, _request: { path: string }, context: { routePath?: string; routeType?: string }) {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const e = err instanceof Error ? err : new Error(String(err));
  const digest = (e as Error & { digest?: unknown }).digest;
  try {
    // Not awaited: a failed page must not wait for the report (the API may
    // be the reason it failed).
    void fetch(`${base}/client-errors`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        source: "render",
        message: `${context.routeType ?? "render"}: ${e.message}${typeof digest === "string" ? ` (digest ${digest})` : ""}`.slice(0, 1000),
        stack: (e.stack ?? "").slice(0, 4000),
        path: context.routePath ?? "/",
      }),
      signal: AbortSignal.timeout(2000),
    }).catch(() => {});
  } catch {
    // reporting is best effort
  }
}
