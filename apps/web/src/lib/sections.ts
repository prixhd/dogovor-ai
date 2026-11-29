/** Site sections from the client's brief (header, mobile menu, footer). */
export const siteSections = [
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
