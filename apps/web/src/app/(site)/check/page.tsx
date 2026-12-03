import type { Metadata } from "next";
import { FileSearch, ListChecks, ShieldCheck, Table2 } from "lucide-react";
import { CheckUpload } from "@/components/check/CheckUpload";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Проверка договора онлайн",
  description: "Загрузите договор в DOCX, PDF или TXT: ИИ найдёт рискованные условия со ссылками на нормы и предложит правки прямо в тексте или таблицей рисков.",
  alternates: { canonical: "/check" },
};

export default function CheckPage() {
  return (
    <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[1fr_1.2fr] lg:py-14">
      <div className="flex flex-col gap-5">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-ai-soft px-3 py-1.5 text-caption font-medium text-ai-strong"><FileSearch className="size-4" />Проверка договора</span>
        <h1 className="font-display text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl">Проверьте договор до подписания</h1>
        <p className="text-lg text-text-2">ИИ найдёт рискованные условия со ссылками на нормы ГК РФ и ТК РФ и предложит, как их исправить.</p>
        <ul className="flex flex-col gap-3 text-text-2">
          <li className="flex gap-3"><ListChecks className="mt-0.5 size-5 shrink-0 text-ai-strong" />Правки прямо в договоре: примите или отклоните каждую и скачайте исправленный DOCX</li>
          <li className="flex gap-3"><Table2 className="mt-0.5 size-5 shrink-0 text-ai-strong" />Или таблица рисков: пункт, риск, серьёзность, предложение и норма</li>
          <li className="flex gap-3"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-success" />Проверки сохраняются в кабинете и в истории ИИ-помощника</li>
        </ul>
        <p className="text-sm text-text-2">ИИ помогает найти риски, но не заменяет консультацию юриста.</p>
      </div>
      <CheckUpload />
    </div>
  );
}
