"use client";

import { useMemo, useState } from "react";
import { Glider } from "@/components/ui/Glider";
import { cn } from "@/lib/cn";
import { groupDigits, stateDuty, type Court, type Kind, type dutyParams } from "@/lib/duty";

const courts: [Court, string][] = [["general", "Суд общей юрисдикции"], ["arbitration", "Арбитражный суд"]];
const kinds: [Kind, string][] = [["claim", "Исковое заявление"], ["order", "Судебный приказ"]];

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

/** State duty for a property claim or a court order (arts. 333.19 and 333.21 of the Tax Code). */
export function DutyCalculator({ initial }: { initial?: ReturnType<typeof dutyParams> }) {
  const [court, setCourt] = useState<Court>(initial?.court ?? "general");
  const [kind, setKind] = useState<Kind>(initial?.kind ?? "claim");
  const [raw, setRaw] = useState(initial?.amount ? groupDigits(initial.amount) : "250 000");
  const amount = Number(raw.replace(/[\s ]/g, "").replace(",", "."));
  const result = useMemo(() => (Number.isFinite(amount) && amount > 0 ? stateDuty(court, kind, amount, "person") : null), [court, kind, amount]);

  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
      <section aria-label="Данные для расчёта" className="flex flex-col gap-5 rounded-2xl border border-line bg-surface p-6">
        <Segmented label="Суд" value={court} options={courts} onChange={setCourt} />
        <Segmented label="Документ" value={kind} options={kinds} onChange={setKind} />
        <label className="flex flex-col gap-2">
          <span className="text-sm font-medium">Цена иска, ₽</span>
          <input
            inputMode="decimal"
            value={raw}
            onChange={(e) => setRaw(e.target.value.slice(0, 20))}
            className="h-12 rounded-xl border border-line bg-bg px-4 text-lg tabular-nums outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10"
            aria-describedby="duty-note"
          />
        </label>
        <p id="duty-note" className="text-sm text-text-2">Для иска о взыскании денег цена иска — сумма требований: долг, неустойка и проценты вместе.</p>
      </section>

      <section aria-live="polite" aria-label="Результат" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-6" data-testid="duty-result">
        {result ? (
          <>
            <p className="text-sm text-text-2">Госпошлина</p>
            <p className="font-display text-4xl font-extrabold tabular-nums">{result.duty.toLocaleString("ru-RU")} ₽</p>
            <p className="text-sm text-text-2">{result.formula}</p>
            <p className="self-start rounded-full bg-tag-green px-2.5 py-1 text-xs font-semibold text-tag-green-fg">{result.article}</p>
          </>
        ) : (
          <p className="text-text-2">Введите цену иска, чтобы посчитать пошлину.</p>
        )}
        <p className="mt-auto border-t border-line pt-3 text-xs leading-relaxed text-text-2">
          Иск неимущественного характера: в суде общей юрисдикции 3 000 ₽ для граждан и 20 000 ₽ для организаций, в арбитраже 15 000 ₽ и 50 000 ₽.
          Ставки — по редакции НК РФ с 08.09.2024. Льготы и особые случаи не учтены: проверьте сумму перед оплатой.
        </p>
      </section>
    </div>
  );
}
