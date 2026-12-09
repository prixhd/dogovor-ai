// Site information that the owner fills in later through the environment:
// contacts and the company's requisites (a placeholder table until the legal
// entity is chosen). Nothing here is hard-coded. Contacts are text people
// copy, never links (owner, 05.12: nobody is sent off the site).

type Env = Record<string, string | undefined>;

export type Contact = { kind: "email" | "phone" | "telegram"; label: string; value: string };

const val = (env: Env, key: string) => (env[key] ?? "").trim();

// Telegram paths that are not usernames.
const reservedTelegram = new Set(["joinchat", "addstickers", "share", "proxy", "socks", "addlist", "addemoji"]);

/** A Telegram username from «@name», «t.me/name», «telegram.me/name» or a
 *  full link (with «www.» and a trailing slash too); null if it cannot be one
 *  (so a stray value never becomes a link). */
export function telegramName(raw: string): string | null {
  const name = raw.trim().replace(/^(?:(?:https?:\/\/)?(?:www\.)?(?:t|telegram)\.me\/)?@?/i, "").replace(/\/+$/, "");
  return /^[A-Za-z0-9_]{4,32}$/.test(name) && !reservedTelegram.has(name.toLowerCase()) ? name : null;
}

/** The site's own contacts (CONTACT_*): they decide whether the contacts
 *  page lists anything. */
export function contactsFrom(env: Env): Contact[] {
  const out: Contact[] = [];
  const email = val(env, "CONTACT_EMAIL");
  const phone = val(env, "CONTACT_PHONE");
  const tg = telegramName(val(env, "CONTACT_TELEGRAM"));
  if (/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) out.push({ kind: "email", label: "Почта", value: email });
  if (/\d{5,}/.test(phone.replace(/[^\d+]/g, ""))) out.push({ kind: "phone", label: "Телефон", value: phone });
  if (tg) out.push({ kind: "telegram", label: "Telegram", value: `@${tg}` });
  return out;
}

export function legalRows(env: Env): { label: string; value: string }[] {
  const rows: [string, string][] = [
    ["Наименование", "LEGAL_NAME"],
    ["ИНН", "LEGAL_INN"],
    ["ОГРН / ОГРНИП", "LEGAL_OGRN"],
    ["Адрес", "LEGAL_ADDRESS"],
  ];
  return rows.map(([label, key]) => ({ label, value: val(env, key) || "будет указано" }));
}

/** The articles section is on (the client kept it, 03.12) unless the owner
 *  turns it off with NEXT_PUBLIC_ARTICLES=0. */
export function articlesEnabled(env: Env = { NEXT_PUBLIC_ARTICLES: process.env.NEXT_PUBLIC_ARTICLES }): boolean {
  return !["0", "false"].includes(val(env, "NEXT_PUBLIC_ARTICLES").toLowerCase());
}

/** Contacts and requisites of this deployment (server side). */
export const siteContacts = () => contactsFrom(process.env);
export const siteLegal = () => legalRows(process.env);
