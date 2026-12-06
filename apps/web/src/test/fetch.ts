import { vi } from "vitest";

/** A JSON response as the Go API sends it. */
export function json(status: number, body: unknown): Response {
  return new Response(JSON.stringify(body), { status, headers: { "Content-Type": "application/json" } });
}

/** Replaces fetch with a mock; each call takes the next reply (the last one repeats). */
export function mockFetch(...replies: (Response | Error | Promise<Response>)[]) {
  let i = 0;
  const fn = vi.fn<(url: RequestInfo | URL, init?: RequestInit) => Promise<Response>>(async () => {
    const r = replies[Math.min(i++, replies.length - 1)];
    if (r instanceof Error) throw r;
    return (await r).clone();
  });
  vi.stubGlobal("fetch", fn);
  return fn;
}

/** Replaces fetch with a handler that answers by URL and request. */
export function routeFetch(handler: (url: string, init: RequestInit) => Response | Promise<Response>) {
  const fn = vi.fn(async (url: unknown, init?: unknown) => (await handler(String(url), (init ?? {}) as RequestInit)).clone());
  vi.stubGlobal("fetch", fn);
  return fn;
}

/** The parsed JSON body of the n-th fetch call. */
export function sentBody(fn: ReturnType<typeof mockFetch>, n = 0): Record<string, unknown> {
  const init = fn.mock.calls[n]?.[1] as RequestInit | undefined;
  return JSON.parse(String(init?.body ?? "{}"));
}

/** A promise you resolve later: for checking the UI while a request is in flight. */
export function deferred<T>() {
  let resolve!: (v: T) => void;
  const promise = new Promise<T>((r) => (resolve = r));
  return { promise, resolve };
}
