import { afterEach, describe, expect, it, vi } from "vitest";
import { fetchPublishedTemplate } from "./templateFetch";

const reply = (status: number, body: unknown = {}) => vi.fn(async () => new Response(JSON.stringify(body), { status }));

afterEach(() => vi.unstubAllGlobals());

describe("fetchPublishedTemplate", () => {
  it("returns the template", async () => {
    vi.stubGlobal("fetch", reply(200, { template: { slug: "zaym" } }));
    expect(await fetchPublishedTemplate("zaym")).toEqual({ slug: "zaym" });
  });

  it("returns null only when the API says there is no such template", async () => {
    vi.stubGlobal("fetch", reply(404));
    expect(await fetchPublishedTemplate("nope")).toBeNull();
  });

  // An outage must not look like a missing page: a 404 drops the template
  // from search results, a 500 is retried.
  it("throws on a server error or when the API is down", async () => {
    vi.stubGlobal("fetch", reply(502));
    await expect(fetchPublishedTemplate("zaym")).rejects.toThrow();
    vi.stubGlobal("fetch", vi.fn(async () => { throw new TypeError("fetch failed"); }));
    await expect(fetchPublishedTemplate("zaym")).rejects.toThrow();
  });
});
