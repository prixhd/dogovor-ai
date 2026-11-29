"use client";

import { Check, RotateCcw, X } from "lucide-react";
import { NormChip } from "./NormChip";
import { DocSheet } from "@/components/constructor/DocSheet";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { findingToOp, severityLabel, type Decision, type Finding } from "@/lib/check";
import type { RenderedDoc } from "@/lib/template";

type Props = {
  findings: Finding[];
  decisions: Record<string, Decision>;
  sheet: RenderedDoc | null;
  highlight: Record<string, "add" | "change" | "remove">;
  onFocus: (i: number) => void;
  onDecide: (i: number, d: Decision | null) => void;
};

/** «Правки в договоре»: the contract with proposed changes to accept or reject. */
export function CheckEdits({ findings, decisions, sheet, highlight, onFocus, onDecide }: Props) {
  return (
    <div className="grid gap-6 lg:grid-cols-[minmax(0,1fr)_400px]">
      <div className="min-w-0 rounded-3xl bg-surface-2/60 p-3 sm:p-8">{sheet ? <DocSheet doc={sheet} highlight={highlight} /> : <Skeleton className="h-[60vh]" />}</div>
      <section aria-label="Предложенные правки" className="flex flex-col gap-3 lg:sticky lg:top-[140px] lg:max-h-[calc(100dvh-160px)] lg:overflow-y-auto">
        {findings.map((f, i) => {
          const op = findingToOp(f, i);
          const d = decisions[String(i)];
          return (
            <article
              key={i}
              onMouseEnter={() => onFocus(i)}
              onFocus={() => onFocus(i)}
              className="flex flex-col gap-2 rounded-2xl border border-line bg-surface p-4"
              data-testid="check-finding"
            >
              <div className="flex flex-wrap items-center gap-2">
                <Tag tone={f.severity === "high" ? "coral" : f.severity === "medium" ? "amber" : "gray"}>{severityLabel(f.severity)}</Tag>
                {f.norm && <NormChip norm={f.norm} verified={f.verified} />}
                {d && <span className="ml-auto text-xs font-semibold text-text-2">{d === "accepted" ? "Принято" : "Отклонено"}</span>}
              </div>
              <p className="text-sm font-medium">{f.risk}</p>
              <p className="text-sm text-text-2">{f.suggestion}</p>
              {op && op.op !== "delete" && f.text && (
                <p className="rounded-xl bg-[#dcf3e9]/60 px-3 py-2 text-[13px] dark:bg-[#15302a]/60">
                  <span className="font-semibold">{op.op === "insert" ? "Новый пункт: " : "Новая редакция: "}</span>
                  {f.text}
                </p>
              )}
              {op?.op === "delete" && <p className="text-[13px] text-text-2">Предлагается удалить этот пункт.</p>}
              {op && !d && (
                <div className="flex gap-2 pt-1">
                  <Button size="sm" variant="secondary" onClick={() => onDecide(i, "accepted")}><Check className="size-4" />Принять</Button>
                  <Button size="sm" variant="ghost" onClick={() => onDecide(i, "rejected")}><X className="size-4" />Отклонить</Button>
                </div>
              )}
              {op && d === "rejected" && (
                <button type="button" onClick={() => onDecide(i, null)} className="flex items-center gap-1.5 self-start text-[13px] text-text-2 hover:text-text"><RotateCcw className="size-3.5" />Вернуть к рассмотрению</button>
              )}
            </article>
          );
        })}
      </section>
    </div>
  );
}
