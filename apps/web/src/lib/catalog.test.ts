import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchCatalog } from "./catalog";

const reply = (status: number, body: unknown = {}) => vi.fn<typeof fetch>(async () => new Response(JSON.stringify(body), { status }));
const down = () => vi.fn(async () => { throw new TypeError("fetch failed"); });

afterEach(() => { vi.unstubAllGlobals(); vi.unstubAllEnvs(); });

describe("fetchCatalog", () => {
  // Only the page is cached (revalidate = 60). No "no-store" (it would make
  // the page dynamic) and no fetch-level cache: Next stores only 200 answers
  // there, so an unpublished item would stay served from it forever.
  it("returns the templates without a fetch-level cache", async () => {
    const f = reply(200, { templates: [{ slug: "zaym" }] });
    vi.stubGlobal("fetch", f);
    expect(await fetchCatalog()).toEqual([{ slug: "zaym" }]);
    const init = (f.mock.calls[0][1] ?? {}) as RequestInit & { next?: unknown };
    expect(init.cache).toBeUndefined();
    expect(init.next).toBeUndefined();
  });

  // At runtime a failed regeneration must throw: Next then keeps serving the
  // last good page instead of caching an empty catalog for a minute.
  it("throws at runtime when the API fails or is down", async () => {
    vi.stubGlobal("fetch", reply(502));
    await expect(fetchCatalog()).rejects.toThrow();
    vi.stubGlobal("fetch", down());
    await expect(fetchCatalog()).rejects.toThrow();
  });

  // next build runs without the API (Docker build): it must not fail.
  it("returns an empty list during next build when the API is unreachable", async () => {
    vi.stubEnv("NEXT_PHASE", "phase-production-build");
    vi.stubGlobal("fetch", down());
    expect(await fetchCatalog()).toEqual([]);
  });
});
