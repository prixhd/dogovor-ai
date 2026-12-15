/** Monthly AI spending as the admin overview shows it. */

export type AIMonth = { requests: number; tokens: number; costRub: number; budgetRub: number; tokenLimit: number; provider: string; model: string; priceRubPer1K?: number };

/** A ruble ceiling requires a finite positive price. */
export function budgetWithoutPrice(m: AIMonth): boolean {
  const price = m.priceRubPer1K ?? 0;
  return m.budgetRub > 0 && (!Number.isFinite(price) || price <= 0);
}

const rub = new Intl.NumberFormat("ru-RU", { style: "currency", currency: "RUB", maximumFractionDigits: 2 });
const num = new Intl.NumberFormat("ru-RU");

/** Share of the tightest ceiling used, 0–100 (null when there is none). */
export function ceilingUsed(m: AIMonth): number | null {
  const shares: number[] = [];
  if (m.budgetRub > 0) shares.push(m.costRub / m.budgetRub);
  if (m.tokenLimit > 0) shares.push(m.tokens / m.tokenLimit);
  if (shares.length === 0) return null;
  return Math.min(100, Math.round(Math.max(...shares) * 100));
}

export function aiMonthRows(m: AIMonth): { label: string; value: string }[] {
  return [
    { label: "Запросов", value: num.format(m.requests) },
    { label: "Токенов", value: m.tokenLimit > 0 ? `${num.format(m.tokens)} из ${num.format(m.tokenLimit)}` : num.format(m.tokens) },
    { label: "Расход", value: m.budgetRub > 0 ? `${rub.format(m.costRub)} из ${rub.format(m.budgetRub)}` : rub.format(m.costRub) },
    { label: "Модель", value: m.model ? `${m.provider}, ${m.model}` : m.provider },
  ];
}
