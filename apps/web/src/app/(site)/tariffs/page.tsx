import type { Metadata } from "next";
import { BadgePercent } from "lucide-react";
import { ComingSoon } from "@/components/landing/ComingSoon";

export const metadata: Metadata = { title: "Тарифы", robots: { index: false } };

export default function TariffsPage() {
  return (
    <ComingSoon
      icon={<BadgePercent className="size-7 text-accent" />}
      title="Тарифы"
      lead="Сейчас всё бесплатно: конструктор, скачивание DOCX и ИИ-помощник с дневным лимитом."
      points={["Бесплатный тариф останется", "Расширенные тарифы для частых пользователей и компаний появятся позже"]}
    />
  );
}
