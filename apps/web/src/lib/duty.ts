// State duty by art. 333.19 (courts of general jurisdiction, magistrates)
// and art. 333.21 (arbitration courts) of the Tax Code in the edition of
// 08.09.2024 (Federal Law No. 259-FZ). The same rates are in
// knowledge/nk-rf.md; the arbitration kinds follow the court's own
// calculator (msk.arbitr.ru/process/duty/calc).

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

// Fixed rates by who files (art. 333.21 subp. 4, 19, 20, 21).
const FIXED: Partial<Record<Kind, Record<Party, number>>> = {
  appeal: { person: 10_000, org: 30_000 },
  cassation: { person: 20_000, org: 50_000 },
  supreme: { person: 30_000, org: 80_000 },
  nonproperty: { person: 15_000, org: 50_000 },
};

/** Kinds counted from a sum: the claim price, the sum in the award. */
export const needsAmount = (kind: Kind) => kind === "claim" || kind === "order" || kind === "writ" || kind === "arbitral";

/** Kinds filed in the first-instance court, which our payment slip fits. */
export const hasSlip = (kind: Kind) => kind === "claim" || kind === "order" || kind === "nonproperty";

type Band = { upTo: number; base: number; over: number; rate: number };

// Each band: amounts up to `upTo` pay `base` plus `rate` of the part over `over`.
const GENERAL: Band[] = [
  { upTo: 100_000, base: 4_000, over: 0, rate: 0 },
  { upTo: 300_000, base: 4_000, over: 100_000, rate: 0.03 },
  { upTo: 500_000, base: 10_000, over: 300_000, rate: 0.025 },
  { upTo: 1_000_000, base: 15_000, over: 500_000, rate: 0.02 },
  { upTo: 3_000_000, base: 25_000, over: 1_000_000, rate: 0.01 },
  { upTo: 8_000_000, base: 45_000, over: 3_000_000, rate: 0.007 },
  { upTo: 24_000_000, base: 80_000, over: 8_000_000, rate: 0.0035 },
  { upTo: 50_000_000, base: 136_000, over: 24_000_000, rate: 0.003 },
  { upTo: 100_000_000, base: 214_000, over: 50_000_000, rate: 0.002 },
  { upTo: Infinity, base: 314_000, over: 100_000_000, rate: 0.0015 },
];
const ARBITRATION: Band[] = [
  { upTo: 100_000, base: 10_000, over: 0, rate: 0 },
  { upTo: 1_000_000, base: 10_000, over: 100_000, rate: 0.05 },
  { upTo: 10_000_000, base: 55_000, over: 1_000_000, rate: 0.03 },
  { upTo: 50_000_000, base: 325_000, over: 10_000_000, rate: 0.01 },
  { upTo: Infinity, base: 725_000, over: 50_000_000, rate: 0.005 },
];

const SCALE = {
  general: { bands: GENERAL, cap: 900_000, orderFloor: 0, article: "ст. 333.19 НК РФ" },
  arbitration: { bands: ARBITRATION, cap: 10_000_000, orderFloor: 8_000, article: "ст. 333.21 НК РФ" },
} as const;

const rub = (n: number) => `${Math.round(n).toLocaleString("ru-RU").replace(/ /g, " ")} ₽`;
const pct = (r: number) => `${(r * 100).toLocaleString("ru-RU")}%`;

export type DutyResult = { duty: number; article: string; formula: string };

/** The duty in whole rubles, the article it comes from and how it was
 *  counted. `amount` is ignored for kinds with a fixed rate. */
export function stateDuty(court: Court, kind: Kind, amount: number | null, party: Party): DutyResult {
  const s = SCALE[court];
  if (court === "general" && kind !== "claim" && kind !== "order") throw new Error("Этот вид заявления есть только в арбитражном суде");
  if (party !== "person" && party !== "org") throw new Error("Неизвестный заявитель");
  const fixed = FIXED[kind];
  if (fixed) {
    return { duty: fixed[party], article: s.article, formula: party === "org" ? "фиксированная ставка для организаций" : "фиксированная ставка для физических лиц" };
  }
  if (amount === null || !Number.isFinite(amount) || amount <= 0) throw new Error("Цена иска должна быть больше нуля");
  const band = s.bands.find((b) => amount <= b.upTo)!;
  let claim = band.base + band.rate * (amount - band.over);
  let formula = band.rate ? `${rub(band.base)} + ${pct(band.rate)} от суммы свыше ${rub(band.over)}` : `${rub(band.base)} (цена иска до ${rub(band.upTo)})`;
  if (claim > s.cap) {
    claim = s.cap;
    formula += `, но не более ${rub(s.cap)}`;
  }
  if (kind === "claim" || kind === "arbitral") return { duty: Math.round(claim), article: s.article, formula };
  if (kind === "writ") return { duty: Math.round(claim * 0.3), article: s.article, formula: `30% от пошлины за иск (${formula})` };
  let order = claim / 2;
  let orderFormula = `50% от пошлины за иск (${formula})`;
  if (order < s.orderFloor) {
    order = s.orderFloor;
    orderFormula += `, но не менее ${rub(s.orderFloor)}`;
  }
  return { duty: Math.round(order), article: s.article, formula: orderFormula };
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
