// Site information that the owner fills in later through the environment:
// contacts (shown only once set) and the company's requisites (a placeholder
// table until the legal entity is chosen). Nothing here is hard-coded.

type Env = Record<string, string | undefined>;

export type Contact = { label: string; value: string; href: string };

const val = (env: Env, key: string) => (env[key] ?? "").trim();

export function contactsFrom(env: Env): Contact[] {
  const out: Contact[] = [];
  const email = val(env, "CONTACT_EMAIL");
  const phone = val(env, "CONTACT_PHONE");
  // A Telegram name may come as «@name», «t.me/name» or a full link.
  const tg = val(env, "CONTACT_TELEGRAM").replace(/^(https?:\/\/)?(t\.me\/)?@?/i, "");
  const tel = phone.replace(/[^\d+]/g, "");
  if (/^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)) out.push({ label: "Почта", value: email, href: `mailto:${email}` });
  if (/\d{5,}/.test(tel)) out.push({ label: "Телефон", value: phone, href: `tel:${tel}` });
  if (/^[A-Za-z0-9_]{4,32}$/.test(tg)) out.push({ label: "Telegram", value: `@${tg}`, href: `https://t.me/${tg}` });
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
