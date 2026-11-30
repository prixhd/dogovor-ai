/**
 * Errors while rendering pages on the Next.js server go to the API, which
 * cleans them and forwards them to GlitchTip. The route template
 * (/d/[id]) is sent, not the real address. Never throws.
 */
export async function onRequestError(err: unknown, _request: { path: string }, context: { routePath?: string; routeType?: string }) {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const e = err instanceof Error ? err : new Error(String(err));
  try {
    await fetch(`${base}/client-errors`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        source: "render",
        message: `${context.routeType ?? "render"}: ${e.message}`.slice(0, 1000),
        stack: (e.stack ?? "").slice(0, 4000),
        path: context.routePath ?? "/",
      }),
      signal: AbortSignal.timeout(3000),
    });
  } catch {
    // reporting is best effort
  }
}
