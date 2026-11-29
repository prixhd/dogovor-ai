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

/** Same rule as the server: positive, at most 2 decimals, spaces allowed. */
export function isRub(v: string): boolean {
  const s = v.replace(/[\s ]/g, "").replace(",", ".");
  return /^\d+(\.\d{1,2})?$/.test(s) && Number(s) > 0;
}

/** Plain text of a calculation for copying into a letter or a claim. */
export function resultText(r: CalcResult, input: { amount: string; from: string; to: string }): string {
  const lines = [
    "Расчёт процентов по ст. 395 ГК РФ",
    `Сумма долга: ${input.amount} ₽, период просрочки: ${formatDate(input.from)} – ${formatDate(input.to)}`,
    "",
    ...r.periods.map((p) => `${formatDate(p.from)} – ${formatDate(p.to)}: ${p.days} дн., ${formatRate(p.rate)}, ${p.yearDays} дн. в году, долг ${formatRub(p.debt)}, проценты ${formatRub(p.interest)}`),
    "",
    `Итого проценты: ${formatRub(r.interest)}`,
    `Долг на конец периода: ${formatRub(r.debtEnd)}`,
  ];
  return lines.join("\n");
}
