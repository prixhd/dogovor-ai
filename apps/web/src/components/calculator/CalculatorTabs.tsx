"use client";

import { useState } from "react";
import { Calculator } from "./Calculator";
import { DutyCalculator } from "./DutyCalculator";
import { Glider } from "@/components/ui/Glider";
import { cn } from "@/lib/cn";
import type { dutyParams, RatesAnswer } from "@/lib/duty";

type Tab = "interest" | "duty";
const tabs: [Tab, string][] = [["interest", "Проценты по ст. 395 ГК РФ"], ["duty", "Госпошлина"]];

/** The two calculators: interest for late payment and the state duty. */
export function CalculatorTabs({ initial, duty, rates }: { initial: Tab; duty?: ReturnType<typeof dutyParams>; rates: RatesAnswer | null }) {
  const [tab, setTab] = useState<Tab>(initial);
  const select = (t: Tab) => {
    setTab(t);
    window.history.replaceState(null, "", t === "duty" ? "?tab=duty" : window.location.pathname);
  };
  return (
    <div className="flex flex-col gap-6">
      <div role="tablist" aria-label="Калькулятор" className="relative flex flex-wrap gap-1 self-start rounded-full border border-line bg-surface p-1">
        <Glider className="rounded-full bg-accent" />
        {tabs.map(([k, l]) => (
          <button key={k} type="button" role="tab" id={`calc-tab-${k}`} aria-selected={tab === k} aria-controls={`calc-panel-${k}`} onClick={() => select(k)} className={cn("relative h-10 rounded-full px-4 text-sm font-medium transition-colors", tab === k ? "text-accent-ink" : "text-text-2 hover:text-text")}>
            {l}
          </button>
        ))}
      </div>
      <div role="tabpanel" id="calc-panel-interest" aria-labelledby="calc-tab-interest" hidden={tab !== "interest"}><Calculator /></div>
      <div role="tabpanel" id="calc-panel-duty" aria-labelledby="calc-tab-duty" hidden={tab !== "duty"}><DutyCalculator initial={duty} rates={rates} /></div>
    </div>
  );
}
