"use client";

import { Plus, Trash2 } from "lucide-react";

export type MoveRow = { id: number; date: string; amount: string };

/** Editable list of dated amounts (partial payments or debt increases). */
export function MoveList({ title, hint, rows, onChange, min, max, kind }: { title: string; hint: string; rows: MoveRow[]; onChange: (r: MoveRow[]) => void; min?: string; max?: string; kind: string }) {
  const set = (id: number, patch: Partial<MoveRow>) => onChange(rows.map((r) => (r.id === id ? { ...r, ...patch } : r)));
  return (
    <fieldset className="flex flex-col gap-2">
      <legend className="text-sm font-medium">{title}</legend>
      <p className="text-xs text-text-2">{hint}</p>
      {rows.map((r, i) => (
        <div key={r.id} className="flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor={`${kind}-date-${r.id}`}>{`${title}: дата ${i + 1}`}</label>
          <input id={`${kind}-date-${r.id}`} type="date" value={r.date} min={min} max={max} onChange={(e) => set(r.id, { date: e.target.value })} className="h-10 min-w-[150px] flex-1 rounded-xl border border-line-strong bg-bg px-3 text-sm outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" />
          <label className="sr-only" htmlFor={`${kind}-amount-${r.id}`}>{`${title}: сумма ${i + 1}`}</label>
          <input id={`${kind}-amount-${r.id}`} inputMode="decimal" placeholder="Сумма, ₽" value={r.amount} onChange={(e) => set(r.id, { amount: e.target.value })} className="h-10 min-w-[110px] flex-1 rounded-xl border border-line-strong bg-bg px-3 text-sm outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" />
          <button type="button" onClick={() => onChange(rows.filter((x) => x.id !== r.id))} aria-label={`Удалить: ${title.toLowerCase()} ${i + 1}`} className="grid size-9 shrink-0 place-items-center rounded-full text-text-2 hover:bg-surface-2 hover:text-danger"><Trash2 className="size-4" /></button>
        </div>
      ))}
      {rows.length < 100 && (
        <button type="button" onClick={() => onChange([...rows, { id: Date.now() + rows.length, date: "", amount: "" }])} className="flex items-center gap-1.5 self-start text-sm font-medium text-ai-strong hover:underline"><Plus className="size-4" />Добавить</button>
      )}
    </fieldset>
  );
}
