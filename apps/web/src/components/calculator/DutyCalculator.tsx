"use client";

import { dutyWarning } from "@/lib/duty";
import { useMemo, useState } from "react";
import { Button } from "@/components/ui/Button";
import { Glider } from "@/components/ui/Glider";
import { cn } from "@/lib/cn";
import { arbitrationKinds, groupDigits, hasSlip, needsAmount, stateDuty, type Court, type Kind, type Party, type RatesAnswer, type dutyParams } from "@/lib/duty";
import { parseRubles } from "@/lib/money";
import { slipCourts, type SlipCourt } from "@/lib/dutySlip";
import { DutySlip } from "./DutySlip";

const courts: [Court, string][] = [["general", "Суд общей юрисдикции"], ["arbitration", "Арбитражный суд"]];
const generalKinds: [Kind, string][] = [["claim", "Исковое заявление"], ["order", "Судебный приказ"]];
const parties: [Party, string][] = [["person", "Физическое лицо"], ["org", "Юридическое лицо"]];

// What the sum is called for kinds counted from one.
const amountLabel: Partial<Record<Kind, string>> = { writ: "Сумма по решению, ₽", arbitral: "Оспариваемая сумма, ₽" };

function Segmented<T extends string>({ label, value, options, onChange }: { label: string; value: T; options: [T, string][]; onChange: (v: T) => void }) {
  return (
    <div role="group" aria-label={label} className="relative flex flex-wrap gap-1 self-start rounded-full border border-line bg-surface p-1">
      <Glider className="rounded-full bg-text" />
      {options.map(([v, l]) => (
        <button key={v} type="button" aria-pressed={value === v} onClick={() => onChange(v)} className={cn("relative h-10 rounded-full px-4 text-sm font-medium transition-colors", value === v ? "text-bg" : "text-text-2 hover:text-text")}>
          {l}
        </button>
      ))}
    </div>
  );
}

/** State duty (arts. 333.19 and 333.21 of the Tax Code): a claim or a
 *  court order in either court, and in an arbitration court the kinds of
 *  filing its own calculator has. The Moscow and Moscow region courts get
 *  a payment slip. Rates come from the server; without them it does not
 *  count. */
export function DutyCalculator({ initial, rates }: { initial?: ReturnType<typeof dutyParams>; rates: RatesAnswer | null }) {
  const [court, setCourt] = useState<Court>(initial?.court ?? "general");
  const [kind, setKind] = useState<Kind>(initial?.kind ?? "claim");
  const [party, setParty] = useState<Party>(initial?.party ?? "person");
  const [raw, setRaw] = useState(initial?.amount ? groupDigits(initial.amount) : "250 000");
  const [slipCourt, setSlipCourt] = useState<SlipCourt | "other" | null>(null);
  const [slipOpen, setSlipOpen] = useState(false);
  // The same reading as the 395 calculator and the server: «1e6» or «0x10»
  // is not a sum (Number() took them as 1 000 000 and 16).
  const amount = parseRubles(raw) ?? NaN;
  const counted = needsAmount(kind);
  const result = useMemo(() => {
    if (!rates || (counted && !(Number.isFinite(amount) && amount > 0))) return null;
    return stateDuty(rates.rates, court, kind, counted ? amount : null, party);
  }, [rates, court, kind, amount, party, counted]);
  const changeCourt = (c: Court) => {
    setCourt(c);
    if (c === "general" && kind !== "claim" && kind !== "order") setKind("claim");
  };
  // A new kind, court or sum: the slip is filled again on purpose.
  const closing =
    <T,>(set: (v: T) => void) =>
    (v: T) => {
      set(v);
      setSlipOpen(false);
    };
  const slipFits = court === "arbitration" && hasSlip(kind) && result !== null;
  if (!rates) {
    return (
      <p role="alert" className="rounded-2xl border border-line bg-surface p-6 text-text-2">
        Калькулятор госпошлины временно недоступен: не удалось загрузить ставки. Обновите страницу чуть позже.
      </p>
    );
  }
  const warning = dutyWarning(rates.changed ? "mismatch" : rates.verification);
  const checked = rates.matchedAt ? new Date(rates.matchedAt).toLocaleDateString("ru-RU", { day: "numeric", month: "long", year: "numeric" }) : null;

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <section aria-label="Данные для расчёта" className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6">
        <Segmented label="Суд" value={court} options={courts} onChange={closing(changeCourt)} />
        {court === "general" ? (
          <Segmented label="Документ" value={kind} options={generalKinds} onChange={closing(setKind)} />
        ) : (
          <>
            <label className="flex flex-col gap-2">
              <span className="text-sm font-medium">Вид заявления</span>
              <select
                value={kind}
                onChange={(e) => closing(setKind)(e.target.value as Kind)}
                className="h-12 rounded-xl border border-line bg-bg px-3 text-sm outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10"
              >
                {arbitrationKinds.map(([v, l]) => (
                  <option key={v} value={v}>{l}</option>
                ))}
              </select>
            </label>
            <Segmented label="Истец" value={party} options={parties} onChange={setParty} />
          </>
        )}
        {counted && (
          <>
            <label className="flex flex-col gap-2">
              <span className="text-sm font-medium">{amountLabel[kind] ?? "Цена иска, ₽"}</span>
              <input
                inputMode="decimal"
                value={raw}
                onChange={(e) => closing(setRaw)(e.target.value.slice(0, 20))}
                className="h-12 rounded-xl border border-line bg-bg px-4 text-lg tabular-nums outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10"
                aria-describedby="duty-note"
              />
            </label>
            <p id="duty-note" className="text-sm text-text-2">
              {kind === "writ" ? "Сумма, которую присудил третейский или иностранный суд." : kind === "arbitral" ? "Сумма по решению третейского суда, которую вы оспариваете." : "Для иска о взыскании денег цена иска — сумма требований: долг, неустойка и проценты вместе."}
            </p>
          </>
        )}
      </section>

      <section aria-live="polite" aria-label="Результат" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-6" data-testid="duty-result">
        {result ? (
          <>
            <p className="text-sm text-text-2">Госпошлина</p>
            <p className="font-display text-4xl font-extrabold tabular-nums">{result.duty.toLocaleString("ru-RU")} ₽</p>
            <p className="text-sm text-text-2">{result.formula}</p>
            <p className="self-start rounded-full bg-tag-green px-2.5 py-1 text-xs font-semibold text-tag-green-fg">{result.article}</p>
            {court === "arbitration" && warning && (
              <p role="status" className="rounded-xl bg-tag-amber px-3 py-2 text-sm text-tag-amber-fg">
                {warning} Перед оплатой сверьте сумму с{" "}
                <a href={rates.courtCalcUrl} target="_blank" rel="noopener noreferrer" className="underline underline-offset-4">калькулятором суда</a>.
              </p>
            )}
          </>
        ) : (
          <p className="text-text-2">Введите цену иска, чтобы посчитать пошлину.</p>
        )}
        {court === "arbitration" && result && !hasSlip(kind) && <p className="text-sm">Реквизиты для оплаты — на сайте суда, куда подаёте.</p>}
        {slipFits && (
          <fieldset className="flex flex-col gap-2 border-t border-line pt-3">
            <legend className="mb-1 text-sm font-medium">Суд для оплаты</legend>
            {slipCourts.map(([v, l]) => (
              <label key={v} className="flex items-center gap-2 text-sm">
                <input type="radio" name="slip-court" value={v} checked={slipCourt === v} onChange={() => closing(setSlipCourt)(v)} className="size-4 accent-[var(--color-accent)]" />
                {l}
              </label>
            ))}
            {slipCourt === "other" && <p className="text-sm text-text-2">Реквизиты возьмите на сайте своего суда: раздел «Государственная пошлина».</p>}
            {(slipCourt === "msk" || slipCourt === "mo") && !slipOpen && (
              <Button className="self-start" onClick={() => setSlipOpen(true)}>Квитанция для оплаты</Button>
            )}
          </fieldset>
        )}
        <p className="mt-auto border-t border-line pt-3 text-xs leading-relaxed text-text-2">
          {court === "general" && "Автоматической сверки ставок общей юрисдикции нет. "}
          {court === "arbitration"
            ? `Сверка с калькулятором арбитражного суда${checked ? ` (последнее совпадение — ${checked})` : ""}. `
            : "Сверьте сумму на сайте суда. "}
          Льготы и особые случаи не учтены: проверьте сумму перед оплатой.
        </p>
      </section>
      {slipFits && slipOpen && (slipCourt === "msk" || slipCourt === "mo") && result && (
        <div className="lg:col-span-2">
          <DutySlip key={slipCourt} rateWarning={warning} court={slipCourt} duty={result.duty} amount={counted ? amount : null} party={party} />
        </div>
      )}
    </div>
  );
}
