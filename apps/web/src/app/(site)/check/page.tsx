import type { Metadata } from "next";
import { FileSearch } from "lucide-react";
import { ComingSoon } from "@/components/landing/ComingSoon";

export const metadata: Metadata = { title: "Проверка договоров", robots: { index: false } };

export default function CheckPage() {
  return (
    <ComingSoon
      icon={<FileSearch className="size-7 text-accent" />}
      title="Проверка договоров"
      lead="Загрузите договор в DOCX или PDF, и ИИ найдёт рискованные условия со ссылками на нормы."
      points={["Результат правками прямо в договоре или отдельной таблицей рисков", "Проверки сохраняются и видны в разделе ИИ-помощника", "Текст договора не отправляется никуда, кроме проверки"]}
    />
  );
}
