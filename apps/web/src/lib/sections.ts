/** Main sections in the header (client's edits of 02.12 and 04.12: the main
 *  ways in on top; the logo leads home). The lawyer's sections show only
 *  once the lawyer's link is set; the calculator, articles and contacts
 *  follow them. Since 05.12 all of them sit behind the header's hamburger
 *  (until the client approves a header layout). */
export const siteSections = [
  { href: "/catalog", label: "Составить документ" },
  { href: "/check", label: "Проверка документов" },
  { href: "/court", label: "Судебные документы", lawyer: true },
  { href: "/lawyer", label: "Помощь юриста", lawyer: true },
  { href: "/ai", label: "ИИ-помощник" },
  { href: "/tariffs", label: "Тарифы" },
] as const;

/** Secondary sections: listed after the main ones in the menu. */
export const calculatorSection = { href: "/calculator", label: "Калькулятор" } as const;

export const contactsSection = { href: "/contacts", label: "Контакты" } as const;
export const articlesSection = { href: "/articles", label: "Статьи" } as const;

export type Section = { href: string; label: string };

/** The header menu: main sections first, then the secondary ones. Kept split
 *  so a header with a visible row (the 04.12 layout) can come back. */
export function headerNav({ articles, contacts, lawyer }: { articles: boolean; contacts: boolean; lawyer: boolean }): { main: Section[]; more: Section[] } {
  const main = siteSections.filter((s) => lawyer || !("lawyer" in s)).map(({ href, label }) => ({ href, label }));
  const more: Section[] = [calculatorSection, ...(articles ? [articlesSection] : []), ...(contacts ? [contactsSection] : [])];
  return { main, more };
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
