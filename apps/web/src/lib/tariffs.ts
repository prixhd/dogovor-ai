import { isBuildPhase } from "./buildPhase";
/** Free daily limits from the API (GET /ai/limits). */
/** unverified: signed in, address not confirmed (equals user when there is no difference). */
export type Limits = { guest: number; user: number; unverified: number; checkCost: number };

/** Used when the API is unreachable at render time (matches .env.example). */
export const defaultLimits: Limits = { guest: 5, user: 30, unverified: 10, checkCost: 5 };

export type Plan = { id: "free" | "standard" | "business"; name: string; price: string; note: string; features: string[]; soon: boolean };

/** «вопрос», «вопроса», «вопросов». */
export function questions(n: number): string {
  const d = n % 10;
  const h = n % 100;
  if (d === 1 && h !== 11) return `${n} вопрос`;
  if (d >= 2 && d <= 4 && (h < 12 || h > 14)) return `${n} вопроса`;
  return `${n} вопросов`;
}

/** The signed-in part of the free AI limit: one number, or two when confirming the address adds more. */
function signedIn(l: Limits): string {
  if (l.unverified < l.user) return `после входа ${questions(l.unverified)} в день, с подтверждённой почтой ${questions(l.user)} в день`;
  return `после входа ${questions(l.user)} в день`;
}

/** Validates the /ai/limits response: positive integers or null (use the fallback). */
export function parseLimits(v: unknown): Limits | null {
  if (!v || typeof v !== "object") return null;
  const o = v as Record<string, unknown>;
  const ok = (x: unknown) => typeof x === "number" && Number.isInteger(x) && x > 0;
  if (!ok(o.guest) || !ok(o.user) || !ok(o.checkCost)) return null;
  const user = o.user as number;
  return { guest: o.guest as number, user, unverified: ok(o.unverified) ? (o.unverified as number) : user, checkCost: o.checkCost as number };
}

/**
 * Tariff cards. The free tariff lists only what works today and says what
 * needs an account. Paid tariffs are a preview (brief: «пока просто визуал»):
 * no prices, no dates, only directions; the client confirms texts and prices.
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
        "Все шаблоны: анкета и предпросмотр без регистрации",
        "После входа: скачивание DOCX, сохранение документов и карточки сторон",
        `ИИ-помощник: гостю ${questions(l.guest)} в день, ${signedIn(l)}`,
        `После входа: составление документа ИИ и проверка договора (проверка стоит ${questions(l.checkCost)} из лимита)`,
      ],
    },
    {
      id: "standard",
      name: "Стандарт",
      price: "Цена уточняется",
      note: "Для тех, кто часто составляет и проверяет договоры. Состав уточняется",
      soon: true,
      features: ["Всё из бесплатного тарифа", "Больше вопросов ИИ и проверок в день", "Проверка длинных договоров"],
    },
    {
      id: "business",
      name: "Бизнес",
      price: "Цена уточняется",
      note: "Для компаний. Состав уточняется",
      soon: true,
      features: ["Всё из тарифа «Стандарт»", "Несколько пользователей в одном аккаунте", "Общие карточки компании"],
    },
  ];
}

export type CompareRow = { label: string; values: [string, string, string] };

/** Rows of the comparison table: free, standard, business. */
export function compareRows(l: Limits): CompareRow[] {
  return [
    { label: "Шаблоны, анкета и предпросмотр", values: ["Все, без регистрации", "Все", "Все"] },
    { label: "Скачивание DOCX и сохранение", values: ["После входа", "Да", "Да"] },
    { label: "Вопросы ИИ в день", values: [l.unverified < l.user ? `${l.guest} гостю, ${l.unverified} после входа, ${l.user} с подтверждённой почтой` : `${l.guest} гостю, ${l.user} после входа`, "Больше", "Больше"] },
    { label: "Составление документа ИИ", values: ["После входа", "Да", "Да"] },
    { label: "Проверка документов", values: [`После входа, ${questions(l.checkCost)} из лимита`, "Чаще и длиннее", "Чаще и длиннее"] },
    { label: "Несколько пользователей", values: ["Нет", "Нет", "Да"] },
  ];
}

/** Limits for the tariffs page; the page (not this fetch) is cached for 60 s. At runtime a failure
 * throws (the last good page stays); during `next build`, which runs without
 * the API, the usual values are used with a note that they may differ. */
export async function fetchLimits(): Promise<{ limits: Limits; exact: boolean }> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/ai/limits`, { signal: AbortSignal.timeout(1500) });
    const parsed = res.ok ? parseLimits(await res.json()) : null;
    if (!parsed) throw new Error(`limits API: HTTP ${res.status}`);
    return { limits: parsed, exact: true };
  } catch (err) {
    if (isBuildPhase()) return { limits: defaultLimits, exact: false };
    throw err;
  }
}
