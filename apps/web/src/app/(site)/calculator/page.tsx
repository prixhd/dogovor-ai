import type { Metadata } from "next";
import { Calculator as CalcIcon } from "lucide-react";
import { Calculator } from "@/components/calculator/Calculator";

export const metadata: Metadata = {
  title: "Калькулятор процентов по ст. 395 ГК РФ",
  description: "Расчёт процентов за пользование чужими денежными средствами по ключевой ставке Банка России: частичные оплаты, увеличение долга, таблица по периодам и скачивание расчёта.",
};

export default function CalculatorPage() {
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-8 px-4 py-10 sm:px-6 lg:py-14">
      <header className="flex max-w-3xl flex-col gap-4">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-surface-2 px-3 py-1.5 text-[13px] font-medium"><CalcIcon className="size-4 text-accent" />Калькулятор</span>
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Проценты по ст. 395 ГК РФ</h1>
        <p className="text-lg text-text-2">Расчёт процентов за пользование чужими денежными средствами по ключевой ставке Банка России, действовавшей в каждом периоде.</p>
      </header>
      <Calculator />
    </div>
  );
}
