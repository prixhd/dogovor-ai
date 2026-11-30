// Text logic of the live employment-contract sheet on the home page: the
// visitor edits a field inside the sheet and the clause text follows.

export type HeroValues = { employer: string; employee: string; position: string; salary: string; probation: number };

export const heroDefaults: HeroValues = {
  employer: "ООО «Ромашка»",
  employee: "Петров Пётр Петрович",
  position: "менеджера по продажам",
  salary: "80 000",
  probation: 3,
};

/** Probation terms in months; art. 70 of the Labour Code caps it at 3 for an ordinary employee. */
export const probationOptions = [0, 1, 2, 3];

/** Clause 1.2 of the sheet for a probation term in months (0 means none). */
export function probationText(months: number): string {
  if (months <= 0) return "Испытание при приёме на работу не устанавливается.";
  return `Работнику устанавливается испытание сроком ${months} ${plural(months, "месяц", "месяца", "месяцев")} (ст. 70 ТК РФ).`;
}

/** Russian word form for a count: 1 месяц, 2 месяца, 5 месяцев, 11 месяцев, 21 месяц. */
export function plural(n: number, one: string, few: string, many: string): string {
  const d = Math.abs(n) % 100;
  if (d >= 11 && d <= 14) return many;
  if (d % 10 === 1) return one;
  if (d % 10 >= 2 && d % 10 <= 4) return few;
  return many;
}

/** A field value as it appears in the sheet: trimmed, or a blank line to fill. */
export function shown(v: string, blank = "________"): string {
  return v.trim() || blank;
}
