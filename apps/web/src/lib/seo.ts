// Structured data (schema.org JSON-LD) for public pages. Only truthful facts:
// the site's name and address. No legal details, ratings or prices until they
// exist (the legal entity is not registered yet).
const SITE_NAME = "договор.ai";

/** The site's public address (APP_URL, read per request; empty counts as unset). */
export const siteUrl = () => process.env.APP_URL || "http://localhost:3000";

const abs = (path: string, base: string) => new URL(path, base).toString();

/** WebSite + Organization for the home page. */
export function siteJsonLd(base: string) {
  const url = abs("/", base);
  return {
    "@context": "https://schema.org",
    "@graph": [
      { "@type": "WebSite", "@id": `${url}#website`, name: SITE_NAME, url, inLanguage: "ru-RU", publisher: { "@id": `${url}#org` } },
      { "@type": "Organization", "@id": `${url}#org`, name: SITE_NAME, url, logo: abs("/apple-icon.png", base) },
    ],
  };
}

/** FAQPage from the questions shown on the page, word for word (the
 * markup must match visible content). */
export function faqJsonLd(items: readonly (readonly [string, string])[]) {
  return {
    "@context": "https://schema.org",
    "@type": "FAQPage",
    mainEntity: items.map(([q, a]) => ({ "@type": "Question", name: q, acceptedAnswer: { "@type": "Answer", text: a } })),
  };
}

/** BreadcrumbList from site paths, in order from the home page. */
export function breadcrumbJsonLd(items: { name: string; path: string }[], base: string) {
  return {
    "@context": "https://schema.org",
    "@type": "BreadcrumbList",
    itemListElement: items.map((it, i) => ({ "@type": "ListItem", position: i + 1, name: it.name, item: abs(it.path, base) })),
  };
}

/** JSON for a <script type="application/ld+json">; "<" is escaped so data
 * (a template title from the admin) can never close the tag. */
export const jsonLdHtml = (data: unknown) => JSON.stringify(data).replace(/</g, "\\u003c");

/** The share preview (Telegram, VK, WhatsApp). A page that sets its own
 * openGraph replaces the inherited one whole, so it must list this again. */
export const SHARE_IMAGE = { url: "/og.png", width: 1200, height: 630, alt: "договор.ai: конструктор юридических документов" };
