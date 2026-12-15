import { sitemapEntries } from "./entries";

export const dynamic = "force-dynamic";

function xml(value: string) {
  return value.replace(/[&<>"']/g, (char) => ({
    "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&apos;",
  })[char]!);
}

export async function GET() {
  try {
    const entries = await sitemapEntries();
    const urls = entries.map(({ url, lastModified, changeFrequency, priority }) => {
      const updated = lastModified instanceof Date ? lastModified.toISOString() : lastModified;
      return `<url><loc>${xml(url)}</loc>${updated ? `<lastmod>${xml(updated)}</lastmod>` : ""}${changeFrequency ? `<changefreq>${changeFrequency}</changefreq>` : ""}${priority !== undefined ? `<priority>${priority}</priority>` : ""}</url>`;
    });
    return new Response(`<?xml version="1.0" encoding="UTF-8"?>\n<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n${urls.join("\n")}\n</urlset>\n`, {
      headers: { "Content-Type": "application/xml; charset=utf-8" },
    });
  } catch {
    return new Response("Карта сайта временно недоступна", {
      status: 503,
      headers: { "Retry-After": "60", "Cache-Control": "no-store" },
    });
  }
}
