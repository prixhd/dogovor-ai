import type { MetadataRoute } from "next";
import { fetchCatalog } from "@/lib/catalog";
import { siteUrl } from "@/lib/seo";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";
import { supportEnabled } from "@/lib/supportConfig";

// Rendered per request (catalog comes from the API, cached 60s); a build
// without a running API must not bake an empty catalog into the page.
export const dynamic = "force-dynamic";

async function fetchArticleSlugs(): Promise<{ slug: string; publishedAt?: string }[]> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/articles`, { cache: "no-store", signal: AbortSignal.timeout(3000) });
    return res.ok ? ((await res.json()) as { articles: { slug: string; publishedAt?: string }[] }).articles : [];
  } catch {
    return [];
  }
}

export default async function sitemap(): Promise<MetadataRoute.Sitemap> {
  const base = siteUrl();
  const withArticles = articlesEnabled();
  // Asked in parallel. An API outage drops the templates from this answer,
  // not the whole sitemap.
  const [templates, articles, support] = await Promise.all([
    fetchCatalog().catch(() => []),
    withArticles ? fetchArticleSlugs() : [],
    supportEnabled(),
  ]);
  return [
    { url: `${base}/`, changeFrequency: "weekly", priority: 1 },
    { url: `${base}/catalog`, changeFrequency: "weekly", priority: 0.9 },
    { url: `${base}/ai`, changeFrequency: "monthly", priority: 0.8 },
    { url: `${base}/check`, changeFrequency: "monthly", priority: 0.8 },
    ...(support ? [{ url: `${base}/lawyer`, changeFrequency: "monthly" as const, priority: 0.7 }, { url: `${base}/court`, changeFrequency: "monthly" as const, priority: 0.7 }] : []),
    { url: `${base}/tariffs`, changeFrequency: "monthly", priority: 0.5 },
    { url: `${base}/calculator`, changeFrequency: "monthly", priority: 0.7 },
    ...(withArticles ? [{ url: `${base}/articles`, changeFrequency: "weekly" as const, priority: 0.6 }] : []),
    ...(siteContacts().length ? [{ url: `${base}/contacts`, changeFrequency: "yearly" as const, priority: 0.4 }] : []),
    ...articles.map((a) => ({ url: `${base}/articles/${a.slug}`, lastModified: a.publishedAt, changeFrequency: "monthly" as const, priority: 0.6 })),
    ...templates.map((t) => ({ url: `${base}/c/${t.slug}`, changeFrequency: "monthly" as const, priority: 0.8 })),
  ];
}
