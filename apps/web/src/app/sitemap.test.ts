import { afterEach, describe, expect, it, vi } from "vitest";
import { deferred, json } from "@/test/fetch";
import { sitemapEntries as sitemap } from "./sitemap.xml/entries";
import { GET } from "./sitemap.xml/route";

afterEach(() => vi.unstubAllGlobals());

// Review 08.12 (async-parallel): the catalog, the articles and the help
// switch are asked at once, not one after another.
describe("sitemap", () => {
  it("asks the API for its three lists in parallel", async () => {
    const urls: string[] = [];
    const replies = new Map<string, ReturnType<typeof deferred<Response>>>();
    vi.stubGlobal("fetch", vi.fn((url: string) => {
      urls.push(url);
      const d = deferred<Response>();
      replies.set(url, d);
      return d.promise;
    }));
    const done = sitemap();
    await vi.waitFor(() => expect(urls).toHaveLength(3));
    for (const [url, d] of replies) {
      if (url.endsWith("/templates")) d.resolve(json(200, { templates: [{ slug: "nda" }] }));
      else if (url.endsWith("/articles")) d.resolve(json(200, { articles: [{ slug: "a1" }] }));
      else d.resolve(json(200, { enabled: true }));
    }
    const urlsOut = (await done).map((e) => e.url);
    expect(urlsOut.some((u) => u.endsWith("/c/nda"))).toBe(true);
    expect(urlsOut.some((u) => u.endsWith("/articles/a1"))).toBe(true);
    expect(urlsOut.some((u) => u.endsWith("/lawyer"))).toBe(true);
  });
});

it("returns a retryable failure during an API outage and recovers on the next request", async () => {
  let failing = true;
  vi.stubGlobal("fetch", vi.fn((url: string) => {
    if (url.endsWith("/templates")) return json(200, { templates: [{ slug: "nda" }] });
    if (url.endsWith("/articles")) return failing ? json(503, {}) : json(200, { articles: [{ slug: "a1" }] });
    return json(200, { enabled: false });
  }));
  const failed = await GET();
  expect(failed.status).toBe(503);
  expect(failed.headers.get("Retry-After")).toBe("60");
  failing = false;
  const recovered = await GET();
  expect(recovered.status).toBe(200);
  expect(await recovered.text()).toContain("/articles/a1</loc>");
});
