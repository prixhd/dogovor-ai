import { cache } from "react";
import type { Template } from "./template";

/** Server-side fetch of a published template. Null means the API answered 404
 * (the page then answers a real 404); any other failure throws, so an API
 * outage shows the error page with a 500 instead of telling search engines
 * the template is gone. Cached per request: metadata and page share one call. */
export const fetchPublishedTemplate = cache(async (slug: string, version?: number): Promise<Template | null> => {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const res = await fetch(`${base}/templates/${encodeURIComponent(slug)}${version ? `?version=${version}` : ""}`, { cache: "no-store" });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`template fetch: HTTP ${res.status}`);
  return ((await res.json()) as { template: Template }).template;
});
