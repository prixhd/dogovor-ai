import type { MetadataRoute } from "next";
import { fetchCatalog } from "@/lib/catalog";
import { siteUrl } from "@/lib/seo";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";
import { supportStatus } from "@/lib/supportConfig";

async function fetchArticleSlugs(): Promise<{ slug: string; publishedAt?: string }[]> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const res = await fetch(`${base}/articles`, { cache: "no-store", signal: AbortSignal.timeout(3000) });
  if (!res.ok) throw new Error(`articles API: ${res.status}`);
  const { articles } = await res.json();
  if (!Array.isArray(articles)) throw new Error("invalid article list");
  return articles;
}

export async function sitemapEntries(): Promise<MetadataRoute.Sitemap> {
  const base = siteUrl();
  const withArticles = articlesEnabled();
  const [templates, articles, support] = await Promise.all([
    fetchCatalog(),
    withArticles ? fetchArticleSlugs() : [],
    supportStatus(),
  ]);
  if (!Array.isArray(templates) || support === "unavailable") throw new Error("sitemap sources unavailable");
  return [
    { url: `${base}/`, changeFrequency: "weekly", priority: 1 },
    { url: `${base}/catalog`, changeFrequency: "weekly", priority: 0.9 },
    { url: `${base}/ai`, changeFrequency: "monthly", priority: 0.8 },
    { url: `${base}/check`, changeFrequency: "monthly", priority: 0.8 },
    ...(support === "enabled" ? [{ url: `${base}/lawyer`, changeFrequency: "monthly" as const, priority: 0.7 }, { url: `${base}/court`, changeFrequency: "monthly" as const, priority: 0.7 }] : []),
    { url: `${base}/tariffs`, changeFrequency: "monthly", priority: 0.5 },
    { url: `${base}/calculator`, changeFrequency: "monthly", priority: 0.7 },
    ...(withArticles ? [{ url: `${base}/articles`, changeFrequency: "weekly" as const, priority: 0.6 }] : []),
    ...(siteContacts().length ? [{ url: `${base}/contacts`, changeFrequency: "yearly" as const, priority: 0.4 }] : []),
    ...articles.map((a) => ({ url: `${base}/articles/${a.slug}`, lastModified: a.publishedAt, changeFrequency: "monthly" as const, priority: 0.6 })),
    ...templates.map((t) => ({ url: `${base}/c/${t.slug}`, changeFrequency: "monthly" as const, priority: 0.8 })),
  ];
}
