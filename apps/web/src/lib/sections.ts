/** Site sections from the client's brief (header, mobile menu, footer). */
export const siteSections = [
  { href: "/", label: "Главная" },
  { href: "/catalog", label: "Шаблоны" },
  { href: "/ai", label: "ИИ-помощник" },
  { href: "/check", label: "Проверка договоров" },
  { href: "/tariffs", label: "Тарифы" },
  { href: "/calculator", label: "Калькулятор" },
] as const;

/** Link into the AI section with a prefilled question. */
export function aiQuestionHref(q: string): string {
  const text = q.trim().slice(0, 1000);
  return text ? `/ai?q=${encodeURIComponent(text)}` : "/ai";
}

/**
 * Link into the AI section in the «Составить документ» mode with the catalog
 * search text (P14). P15 turns the mode into real drafting.
 */
export function aiDraftHref(q: string): string {
  const text = q.trim().slice(0, 1000);
  return text ? `/ai?mode=draft&q=${encodeURIComponent(text)}` : "/ai?mode=draft";
}

const DRAFT_HEAD = "Мне нужен документ: «";
const DRAFT_TAIL = "». Какой документ подойдёт и что в нём обязательно указать?";

/**
 * Question prefilled in the AI chat for the draft mode (not sent automatically).
 * Fits the chat input limit of 1000 characters.
 */
export function draftPrompt(q: string): string {
  const text = [...q.trim()].slice(0, 1000 - DRAFT_HEAD.length - DRAFT_TAIL.length).join("").trim();
  return text
    ? `${DRAFT_HEAD}${text}${DRAFT_TAIL}`
    : "Мне нужен документ, которого нет в каталоге. Какой документ подойдёт и что в нём обязательно указать?";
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
