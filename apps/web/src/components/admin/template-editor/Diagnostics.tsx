"use client";

import { AlertCircle, AlertTriangle, CheckCircle2 } from "lucide-react";
import type { Diagnostic } from "@/lib/adminTemplates";
import { cn } from "@/lib/cn";

export function Diagnostics({ items, checking, onGoto }: { items: Diagnostic[]; checking: boolean; onGoto: (line: number) => void }) {
  const errors = items.filter((d) => !d.warning);
  if (!items.length) {
    return (
      <p className="flex items-center gap-2 rounded-xl bg-[#dcf3e9] px-3 py-2 text-sm text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]" data-testid="diagnostics-ok">
        <CheckCircle2 className="size-4" />{checking ? "Проверяем…" : "Ошибок нет"}
      </p>
    );
  }
  return (
    <ul className="flex flex-col gap-1.5" aria-label="Ошибки шаблона" data-testid="diagnostics">
      {items.map((d, i) => (
        <li key={i}>
          <button
            type="button"
            onClick={() => d.line >= 0 && onGoto(d.line)}
            className={cn("flex w-full items-start gap-2 rounded-xl px-3 py-2 text-left text-sm", d.warning ? "bg-[#fbeccb]/70 text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]" : "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]")}
          >
            {d.warning ? <AlertTriangle className="mt-0.5 size-4 shrink-0" /> : <AlertCircle className="mt-0.5 size-4 shrink-0" />}
            <span>{d.line > 0 && <b>Строка {d.line}: </b>}{d.line === 0 && <b>Описание: </b>}{d.message}</span>
          </button>
        </li>
      ))}
      {errors.length > 0 && <li className="px-1 text-xs text-text-2">Пока есть ошибки, сохранить версию нельзя. Предупреждения сохранению не мешают.</li>}
    </ul>
  );
}
