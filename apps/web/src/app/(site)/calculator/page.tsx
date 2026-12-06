import type { Metadata } from "next";
import { Calculator as CalcIcon } from "lucide-react";
import { CalculatorTabs } from "@/components/calculator/CalculatorTabs";
import { dutyParams } from "@/lib/duty";
import { fetchDutyRates } from "@/lib/dutyRates";

export const metadata: Metadata = {
  title: "Калькулятор процентов по ст. 395 ГК РФ и госпошлины",
  description: "Проценты за пользование чужими денежными средствами по ключевой ставке Банка России и госпошлина в суд общей юрисдикции и арбитраж: иск, приказ, жалобы. Квитанция для оплаты в Арбитражный суд г. Москвы и Московской области.",
  alternates: { canonical: "/calculator" },
};

type Search = { tab?: string | string[]; amount?: string | string[]; court?: string | string[]; kind?: string | string[]; party?: string | string[] };

export default async function CalculatorPage({ searchParams }: { searchParams: Promise<Search> }) {
  const sp = await searchParams;
  const tab = sp.tab === "duty" ? "duty" : "interest";
  // The AI chat's duty card opens the duty calculator with its own values.
  const duty = dutyParams(sp);
  const rates = await fetchDutyRates();
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-8 px-4 py-10 sm:px-6 lg:py-14">
      <header className="flex max-w-3xl flex-col gap-4">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-surface-2 px-3 py-1.5 text-caption font-medium"><CalcIcon className="size-4 text-accent" />Калькулятор</span>
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Калькуляторы для споров</h1>
        <p className="text-lg text-text-2">Проценты за просрочку по ключевой ставке Банка России и госпошлина за обращение в суд.</p>
      </header>
      <CalculatorTabs initial={tab} duty={duty} rates={rates} />
    </div>
  );
}
