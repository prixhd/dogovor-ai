import { fetchCatalog } from "@/lib/catalog";
import { buildLlmsTxt } from "@/lib/llmsTxt";
import { siteUrl } from "@/lib/seo";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";
import { supportEnabled } from "@/lib/supportConfig";

// Per request like the sitemap: the catalog comes from the API, and a build
// without a running API must not bake an empty list in.
export const dynamic = "force-dynamic";

export async function GET() {
  const [templates, support] = await Promise.all([fetchCatalog().catch(() => []), supportEnabled()]);
  const body = buildLlmsTxt({ base: siteUrl(), templates, support, articles: articlesEnabled(), contacts: siteContacts().length > 0 });
  return new Response(body, { headers: { "Content-Type": "text/plain; charset=utf-8", "Cache-Control": "public, max-age=3600" } });
}
