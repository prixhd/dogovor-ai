/** Free daily limits from the API (GET /ai/limits). */
export type Limits = { guest: number; user: number; checkCost: number };

/** Used when the API is unreachable at render time (matches .env.example). */
export const defaultLimits: Limits = { guest: 5, user: 30, checkCost: 5 };

export type Plan = { id: "free" | "standard" | "business"; name: string; price: string; note: string; features: string[]; soon: boolean };

/** «вопрос», «вопроса», «вопросов». */
function questions(n: number): string {
  const d = n % 10;
  const h = n % 100;
  if (d === 1 && h !== 11) return `${n} вопрос`;
  if (d >= 2 && d <= 4 && (h < 12 || h > 14)) return `${n} вопроса`;
  return `${n} вопросов`;
}

/**
 * Tariff cards. Paid tariffs are a preview only (brief: «пока просто визуал»):
 * texts and prices are placeholders until the client confirms them.
 */
export function plans(l: Limits): Plan[] {
  return [
    {
      id: "free",
      name: "Бесплатно",
      price: "0 ₽",
      note: "Всё, что есть на сайте сейчас",
      soon: false,
      features: [
        "Все шаблоны и скачивание DOCX",
        "Карточки сторон и сохранение документов в кабинете",
        `ИИ-помощник: гостю ${questions(l.guest)} в день, после входа ${questions(l.user)} в день`,
        "Составление документа ИИ по описанию",
        `Проверка договора (стоит ${questions(l.checkCost)} из лимита)`,
      ],
    },
    {
      id: "standard",
      name: "Стандарт",
      price: "Цена уточняется",
      note: "Для тех, кто часто составляет и проверяет договоры",
      soon: true,
      features: ["Всё из бесплатного тарифа", "Больше вопросов ИИ и проверок в день", "Проверка длинных договоров", "Приоритетная очередь ИИ"],
    },
    {
      id: "business",
      name: "Бизнес",
      price: "Цена уточняется",
      note: "Для компаний и юристов",
      soon: true,
      features: ["Всё из тарифа «Стандарт»", "Несколько пользователей в одном аккаунте", "Общие карточки компании и шаблоны", "Поддержка и помощь юриста"],
    },
  ];
}

export type CompareRow = { label: string; values: [string, string, string] };

/** Rows of the comparison table: free, standard, business. */
export function compareRows(l: Limits): CompareRow[] {
  return [
    { label: "Шаблоны и DOCX", values: ["Все", "Все", "Все"] },
    { label: "Вопросы ИИ в день", values: [`${l.user} после входа, ${l.guest} гостю`, "Больше", "Больше"] },
    { label: "Составление документа ИИ", values: ["Да", "Да", "Да"] },
    { label: "Проверка договора", values: [`Да, ${questions(l.checkCost)} из лимита`, "Чаще и длиннее", "Чаще и длиннее"] },
    { label: "Сохранение в кабинете и история", values: ["Да", "Да", "Да"] },
    { label: "Несколько пользователей", values: ["—", "—", "Да"] },
    { label: "Помощь юриста", values: ["—", "—", "Да"] },
  ];
}
