// The state duty payment slip for the Moscow and Moscow region arbitration
// courts. The requisites come from the API (checked daily against the
// courts' own slips); the payer's name, address, the defendant and the
// subject stay in the browser.

export type SlipCourt = "msk" | "mo";

export const slipCourts: [SlipCourt | "other", string][] = [
  ["msk", "Арбитражный суд г. Москвы"],
  ["mo", "Арбитражный суд Московской области"],
  ["other", "Другой суд"],
];

export const slipSites: Record<SlipCourt, string> = { msk: "msk.arbitr.ru", mo: "asmo.arbitr.ru" };

/** The court's own slip with the sums filled in, as its calculator links it. */
export function courtInvoiceUrl(court: SlipCourt, duty: number, amount: number | null): string {
  const q = new URLSearchParams({ gp: String(Math.round(duty)) });
  if (amount && amount > 0) q.set("sum", String(amount));
  return `https://${slipSites[court]}/process/duty/invoice?${q}`;
}

/** The court's sample payment order (organisations pay from their account). */
export const paymentOrderUrl = (court: SlipCourt) => `https://${slipSites[court]}/process/duty/commission`;

/** «1 000 000 руб. 50 коп.»: a claim price may have kopecks, a slip shows them. */
export function slipMoney(n: number): string {
  const cents = Math.round(n * 100);
  const rub = Math.floor(cents / 100);
  return `${rub.toLocaleString("ru-RU").replace(/\s/g, " ")} руб. ${String(cents % 100).padStart(2, "0")} коп.`;
}

export type PurposeParts = { defendant?: string; subject?: string; caseNo?: string };

// «к (наименование ответчика…)», «о (предмет спора)», «по делу (№ дела …)».
const PLACEHOLDER = /\s*(к|о|по делу)\s*\(([^()]*)\)/g;

/** The court's purpose text with the brackets filled in; an empty one goes
 *  away with its preposition. */
export function fillPurpose(template: string, p: PurposeParts): string {
  return template
    .replace(PLACEHOLDER, (_m, prep: string, hint: string) => {
      const h = hint.toLowerCase();
      const v = (h.includes("ответчик") ? p.defendant : h.includes("предмет") ? p.subject : h.includes("дела") ? p.caseNo : "")?.trim();
      return v ? ` ${prep} ${v}` : "";
    })
    .trim();
}

export type Requisites = {
  payee: string;
  inn: string;
  kpp: string;
  account: string;
  bank: string;
  bik: string;
  corrAccount: string;
  oktmo: string;
  kbk: string;
  purpose: string;
};

export type RequisitesAnswer = { verification?: string; matchedAt?: string | null; available: boolean; site: string; courtInvoiceUrl: string; requisites?: Requisites; checkedAt?: string };

/** The requisites for the slip; only the court's name goes to the API. */
export async function fetchRequisites(court: SlipCourt): Promise<RequisitesAnswer> {
  const r = await fetch(`/api/duty/requisites?court=${court}`);
  if (!r.ok) throw new Error("Не удалось загрузить реквизиты");
  return r.json();
}
