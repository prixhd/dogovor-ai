/** Art. 395 calculator: response of POST /calc/395 (amounts are "1234.56"). */
export type CalcPeriod = { from: string; to: string; days: number; yearDays: number; rate: string; debt: string; interest: string };
export type CalcResult = { periods: CalcPeriod[]; interest: string; debtEnd: string };

/** «1 234,56 ₽» from "1234.56". */
export function formatRub(v: string): string {
  const [whole, frac = "00"] = v.split(".");
  return `${whole.replace(/\B(?=(\d{3})+(?!\d))/g, " ")},${frac.padEnd(2, "0")} ₽`.replace(/ /g, " ");
}

/** «16,5 %» from "16.50", «21 %» from "21.00". */
export function formatRate(v: string): string {
  return `${v.replace(/\.?0+$/, "").replace(".", ",")} %`;
}

/** «05.01.2024» from "2024-01-05". */
export function formatDate(v: string): string {
  const [y, m, d] = v.split("-");
  return `${d}.${m}.${y}`;
}

/** Same rule as the server: digits, at most 2 decimals, spaces allowed, up to 10 bn ₽. */
export function isRub(v: string): boolean {
  const s = v.replace(/[\s\u00a0\u202f]/g, "").replace(",", ".");
  return /^\d{1,13}(\.\d{1,2})?$/.test(s) && Number(s) > 0 && Number(s) <= 10_000_000_000;
}

/** The rate in effect on a day (ignores rates announced for later dates). */
export function currentRate<T extends { from: string }>(rates: T[], today: string): T | undefined {
  return rates.filter((r) => r.from <= today).at(-1);
}

export type CalcInput = {
  amount: string;
  from: string;
  to: string;
  payments: { date: string; amount: string }[];
  increases: { date: string; amount: string }[];
  excludeMoratorium: boolean;
  ratesNote: string;
};

/** Plain text of a calculation for copying: every input needed to re-check it. */
export function resultText(r: CalcResult, input: CalcInput): string {
  const moves = (label: string, ms: { date: string; amount: string }[]) =>
    ms.length ? [`${label}: ${ms.map((m) => `${formatDate(m.date)} — ${m.amount} ₽`).join("; ")}`] : [];
  return [
    "Расчёт процентов по ст. 395 ГК РФ",
    `Сумма долга: ${input.amount} ₽, период просрочки: ${formatDate(input.from)} – ${formatDate(input.to)}`,
    ...moves("Частичные оплаты", input.payments),
    ...moves("Увеличение долга", input.increases),
    ...(input.excludeMoratorium ? ["Период с 01.04.2022 по 01.10.2022 исключён из расчёта"] : []),
    "",
    ...r.periods.map((p) => `${formatDate(p.from)} – ${formatDate(p.to)}: ${p.days} дн., ${formatRate(p.rate)}, ${p.yearDays} дн. в году, долг ${formatRub(p.debt)}, проценты ${formatRub(p.interest)}`),
    "",
    `Итого проценты: ${formatRub(r.interest)}`,
    `Долг на конец периода: ${formatRub(r.debtEnd)}`,
    `Ставки: ${input.ratesNote}`,
    "Расчёт справочный: по ключевой ставке Банка России, дни считаются включительно, год 365 или 366 дней. Если договор или закон устанавливает другой размер процентов, считайте по нему.",
  ].join("\n");
}
