// State duty by art. 333.19 (courts of general jurisdiction, magistrates)
// and art. 333.21 (arbitration courts) of the Tax Code. The rates come from
// the server (GET /duty/rates): they live in the database and are checked
// daily against the arbitration court's calculator
// (msk.arbitr.ru/process/duty/calc, whose kinds we follow). The server
// counts the chat's sums the same way (apps/api/internal/calc/duty.go).

export type Court = "general" | "arbitration";
export type Kind = "claim" | "order" | "appeal" | "cassation" | "supreme" | "writ" | "arbitral" | "nonproperty";
export type Party = "person" | "org";

/** The kinds of filing in an arbitration court, labelled as on the court's site. */
export const arbitrationKinds: [Kind, string][] = [
  ["claim", "Заявление имущественного характера, подлежащее оценке"],
  ["order", "Заявление о выдаче судебного приказа"],
  ["appeal", "Апелляционная жалоба, а также кассационная жалоба на судебный приказ"],
  ["cassation", "Кассационная жалоба"],
  ["supreme", "Кассационная или надзорная жалоба в Верховный Суд РФ"],
  ["writ", "Выдача исполнительных листов (на решение третейского или иностранного суда)"],
  ["arbitral", "Отмена решения третейского суда"],
  ["nonproperty", "Прочее: иск неимущественного характера"],
];

/** Kinds counted from a sum: the claim price, the sum in the award. */
export const needsAmount = (kind: Kind) => kind === "claim" || kind === "order" || kind === "writ" || kind === "arbitral";

/** Kinds filed in the first-instance court, which our payment slip fits. */
export const hasSlip = (kind: Kind) => kind === "claim" || kind === "order" || kind === "nonproperty";

/** Amounts up to `upTo` (null: no upper bound) pay `base` plus `rate` of the part over `over`. */
export type Band = { upTo: number | null; base: number; over: number; rate: number };
export type Scale = { bands: Band[]; cap: number; orderFloor: number; orderShare: number; writShare: number };
export type DutyRates = { general: Scale; arbitration: Scale; fixed: Record<"appeal" | "cassation" | "supreme" | "nonproperty", Record<Party, number>> };
export function dutyWarning(status?: string, subject = "Ставки арбитражного суда") {
  switch (status) {
    case "ok": return "";
    case "mismatch": return subject + " отличаются от данных на сайте суда.";
    case "check_failed": return subject + " не удалось сверить при последней проверке.";
    default: return subject + " требуют проверки. Свежей сверки нет.";
  }
}

export type RatesAnswer = { verification?: string; matchedAt?: string | null; rates: DutyRates; changed: boolean; checkedAt: string | null; courtCalcUrl: string };

const ARTICLE: Record<Court, string> = { general: "ст. 333.19 НК РФ", arbitration: "ст. 333.21 НК РФ" };
const FIXED_KINDS = ["appeal", "cassation", "supreme", "nonproperty"] as const;

const isNum = (v: unknown): v is number => typeof v === "number" && Number.isFinite(v);

function isScale(v: unknown): v is Scale {
  if (!v || typeof v !== "object") return false;
  const s = v as Record<string, unknown>;
  if (!Array.isArray(s.bands) || s.bands.length < 2 || ![s.cap, s.orderFloor, s.orderShare, s.writShare].every(isNum)) return false;
  return s.bands.every((b: unknown, i: number, all: unknown[]) => {
    if (!b || typeof b !== "object") return false;
    const o = b as Record<string, unknown>;
    const last = i === all.length - 1;
    return [o.base, o.over, o.rate].every(isNum) && (last ? o.upTo === null : isNum(o.upTo));
  });
}

/** Validates the GET /duty/rates answer; null: the calculator cannot count. */
export function parseRatesAnswer(v: unknown): RatesAnswer | null {
  if (!v || typeof v !== "object") return null;
  const a = v as Record<string, unknown>;
  const r = a.rates as Record<string, unknown> | undefined;
  if (!r || typeof a.changed !== "boolean" || !isScale(r.general) || !isScale(r.arbitration)) return null;
  const f = r.fixed as Record<string, Record<string, unknown>> | undefined;
  if (!f || !FIXED_KINDS.every((k) => isNum(f[k]?.person) && isNum(f[k]?.org))) return null;
  return { verification: a.changed ? "mismatch" : typeof a.verification === "string" ? a.verification : "stale", matchedAt: typeof a.matchedAt === "string" ? a.matchedAt : null, rates: r as unknown as DutyRates, changed: a.changed, checkedAt: typeof a.checkedAt === "string" ? a.checkedAt : null, courtCalcUrl: typeof a.courtCalcUrl === "string" ? a.courtCalcUrl : "https://msk.arbitr.ru/process/duty/calc" };
}

const rub = (n: number) => `${Math.round(n).toLocaleString("ru-RU").replace(/ /g, " ")} ₽`;
const pct = (r: number) => `${(r * 100).toLocaleString("ru-RU")}%`;

export type DutyResult = { duty: number; article: string; formula: string };

/** The duty in whole rubles by `rates`, the article it comes from and how
 *  it was counted. `amount` is ignored for kinds with a fixed rate. */
export function stateDuty(rates: DutyRates, court: Court, kind: Kind, amount: number | null, party: Party): DutyResult {
  const s = rates[court];
  const article = ARTICLE[court];
  if (court === "general" && kind !== "claim" && kind !== "order") throw new Error("Этот вид заявления есть только в арбитражном суде");
  if (party !== "person" && party !== "org") throw new Error("Неизвестный заявитель");
  const fixed = (FIXED_KINDS as readonly string[]).includes(kind) ? rates.fixed[kind as (typeof FIXED_KINDS)[number]] : undefined;
  if (fixed) {
    return { duty: Math.round(fixed[party]), article, formula: party === "org" ? "фиксированная ставка для организаций" : "фиксированная ставка для физических лиц" };
  }
  if (amount === null || !Number.isFinite(amount) || amount <= 0) throw new Error("Цена иска должна быть больше нуля");
  const band = s.bands.find((b) => b.upTo !== null && amount <= b.upTo) ?? s.bands[s.bands.length - 1];
  let claim = band.base + band.rate * (amount - band.over);
  let formula = band.rate ? `${rub(band.base)} + ${pct(band.rate)} от суммы свыше ${rub(band.over)}` : band.upTo !== null ? `${rub(band.base)} (цена иска до ${rub(band.upTo)})` : rub(band.base);
  if (claim > s.cap) {
    claim = s.cap;
    formula += `, но не более ${rub(s.cap)}`;
  }
  if (kind === "claim" || kind === "arbitral") return { duty: Math.round(claim), article, formula };
  if (kind === "writ") return { duty: Math.round(claim * s.writShare), article, formula: `${pct(s.writShare)} от пошлины за иск (${formula})` };
  let order = claim * s.orderShare;
  let orderFormula = `${pct(s.orderShare)} от пошлины за иск (${formula})`;
  if (order < s.orderFloor) {
    order = s.orderFloor;
    orderFormula += `, но не менее ${rub(s.orderFloor)}`;
  }
  return { duty: Math.round(order), article, formula: orderFormula };
}

type Param = string | string[] | undefined;
const first = (v: Param) => (Array.isArray(v) ? v[0] : v) ?? "";

/** Calculator values from a link (the AI chat's duty card); anything odd
 *  falls back to the defaults. */
export function dutyParams(p: { amount?: Param; court?: Param; kind?: Param; party?: Param }): { amount: number | null; court: Court; kind: Kind; party: Party } {
  const raw = first(p.amount);
  const n = /^\d{1,13}$/.test(raw) ? Number(raw) : 0;
  const court: Court = first(p.court) === "arbitration" ? "arbitration" : "general";
  const k = first(p.kind);
  const known = court === "arbitration" ? arbitrationKinds.some(([v]) => v === k) : k === "claim" || k === "order";
  return {
    amount: n > 0 ? n : null,
    court,
    kind: known ? (k as Kind) : "claim",
    party: first(p.party) === "org" ? "org" : "person",
  };
}

/** «500 000» as typed in the calculator's field. */
export const groupDigits = (n: number) => Math.round(n).toLocaleString("ru-RU").replace(/\s/g, " ");

/** What the court's calculator tells (the arbitration scale and the fixed sums). */
export type CourtRates = Pick<DutyRates, "arbitration" | "fixed">;
export type RateRow = { label: string; ours: string; seen: string; diff: boolean };

const bandText = (b: Band | undefined, first: boolean) => {
  if (!b) return "—";
  if (first) return rub(b.base);
  const head = `${rub(b.base)} + ${pct(b.rate)} от суммы свыше ${rub(b.over)}`;
  return b.upTo === null ? head : `${head}, до ${rub(b.upTo)}`;
};

const FIXED_LABELS: Record<(typeof FIXED_KINDS)[number], string> = {
  appeal: "Апелляция",
  cassation: "Кассация",
  supreme: "Верховный Суд",
  nonproperty: "Неимущественный иск",
};

/** Admin: our arbitration rates next to what the court's calculator shows,
 *  row by row; `diff` marks what differs. Without a read the court's side is «—». */
export function courtRateRows(ours: CourtRates, seen: CourtRates | null): RateRow[] {
  const rows: [string, (r: CourtRates) => string][] = [];
  const n = Math.max(ours.arbitration.bands.length, seen?.arbitration.bands.length ?? 0);
  const firstUpTo = ours.arbitration.bands[0]?.upTo;
  for (let i = 0; i < n; i++) {
    rows.push([i === 0 && firstUpTo != null ? `Цена иска до ${rub(firstUpTo)}` : `Ступень ${i + 1}`, (r) => bandText(r.arbitration.bands[i], i === 0)]);
  }
  rows.push(["Не более", (r) => rub(r.arbitration.cap)]);
  rows.push(["Судебный приказ", (r) => `${pct(r.arbitration.orderShare)} от пошлины за иск, не менее ${rub(r.arbitration.orderFloor)}`]);
  rows.push(["Исполнительный лист", (r) => `${pct(r.arbitration.writShare)} от пошлины за иск`]);
  for (const k of FIXED_KINDS) {
    rows.push([`${FIXED_LABELS[k]}: физлицо / организация`, (r) => (r.fixed[k] ? `${rub(r.fixed[k].person)} / ${rub(r.fixed[k].org)}` : "—")]);
  }
  return rows.map(([label, text]) => {
    const o = text(ours);
    const s = seen ? text(seen) : "—";
    return { label, ours: o, seen: s, diff: !!seen && o !== s };
  });
}
