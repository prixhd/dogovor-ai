/** Main sections in the header (client's edits of 02.12: the main ways in on
 *  top; the logo leads home). «Контакты» is added when contacts are set. */
export const siteSections = [
  { href: "/catalog", label: "Составить документ" },
  { href: "/check", label: "Проверка договора" },
  { href: "/ai", label: "ИИ-помощник" },
  { href: "/calculator", label: "Калькулятор" },
  { href: "/tariffs", label: "Тарифы" },
] as const;

export const contactsSection = { href: "/contacts", label: "Контакты" } as const;
export const articlesSection = { href: "/articles", label: "Статьи" } as const;

type Section = { href: string; label: string };

/** The header menu: main sections, then articles and contacts when they are on. */
export function headerNav({ articles, contacts }: { articles: boolean; contacts: boolean }): Section[] {
  return [...siteSections, ...(articles ? [articlesSection] : []), ...(contacts ? [contactsSection] : [])];
}

/** Link into the AI section with a prefilled question. */
export function aiQuestionHref(q: string): string {
  const text = q.trim().slice(0, 1000);
  return text ? `/ai?q=${encodeURIComponent(text)}` : "/ai";
}

/**
 * Link into the AI section in the «Составить документ» mode with the catalog
 * search text as the description.
 */
export function aiDraftHref(q: string): string {
  const text = q.trim().slice(0, 1000);
  return text ? `/ai?mode=draft&q=${encodeURIComponent(text)}` : "/ai?mode=draft";
}

/** First value of a query parameter that may be repeated (?q=a&q=b), max 1000 chars. */
export function firstParam(v: string | string[] | undefined): string {
  const one = Array.isArray(v) ? v[0] : v;
  return (one ?? "").slice(0, 1000);
}

/** Active state for a header link: home matches exactly, others by prefix. */
export function isActiveSection(href: string, path: string): boolean {
  return href === "/" ? path === "/" : path === href || path.startsWith(href + "/");
}
