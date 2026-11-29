import type { Metadata } from "next";
import { Calculator } from "lucide-react";
import { ComingSoon } from "@/components/landing/ComingSoon";

export const metadata: Metadata = { title: "Калькулятор процентов по ст. 395 ГК РФ", robots: { index: false } };

export default function CalculatorPage() {
  return (
    <ComingSoon
      icon={<Calculator className="size-7 text-accent" />}
      title="Калькулятор процентов по ст. 395 ГК РФ"
      lead="Расчёт процентов за пользование чужими денежными средствами по ключевой ставке Банка России."
      points={["Расчёт по периодам ставки с таблицей", "Частичные оплаты и увеличение долга", "Скачивание расчёта"]}
    />
  );
}
