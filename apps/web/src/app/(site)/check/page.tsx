import type { Metadata } from "next";
import { FileSearch, ListChecks, ShieldCheck, Table2, UserRound } from "lucide-react";
import { AICheckWarning } from "@/components/check/AICheckWarning";
import { CheckUpload } from "@/components/check/CheckUpload";
import { SupportButton } from "@/components/support/SupportButton";
import { supportEnabled } from "@/lib/supportConfig";
import { AuroraBackground } from "@/components/ui/AuroraBackground";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Проверка документов онлайн",
  description: "Загрузите договор в DOCX, PDF или TXT: ИИ найдёт рискованные условия со ссылками на нормы и предложит правки прямо в тексте или таблицей рисков.",
  alternates: { canonical: "/check" },
};

/** Client, 04.12: two ways to check — the AI (upload on the right) and, once
 *  the lawyer's link is set, a lawyer. The AI checks contracts, the lawyer
 *  any document: hence «документ» in the title and «договор» in the AI part. */
export default async function CheckPage() {
  const lawyer = await supportEnabled();
  return (
    <div className="relative isolate">
      <AuroraBackground corner="left" className="inset-x-0 -top-16 h-[620px]" />
      <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[1fr_1.2fr] lg:py-14">
        <div className="flex flex-col gap-5">
          <span className="inline-flex items-center gap-2 self-start rounded-full bg-ai-soft px-3 py-1.5 text-caption font-medium text-ai-strong"><FileSearch className="size-4" />Проверка документов</span>
          <h1 className="font-display text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl">Проверьте документ до подписания</h1>
          <h2 className="font-display text-xl font-bold">Проверка ИИ</h2>
          <p className="text-lg text-text-2">ИИ проверит договор: найдёт рискованные условия со ссылками на нормы ГК РФ и ТК РФ и предложит, как их исправить.</p>
          <ul className="flex flex-col gap-3 text-text-2">
            <li className="flex gap-3"><ListChecks className="mt-0.5 size-5 shrink-0 text-ai-strong" />Правки прямо в договоре: примите или отклоните каждую и скачайте исправленный DOCX</li>
            <li className="flex gap-3"><Table2 className="mt-0.5 size-5 shrink-0 text-ai-strong" />Или таблица рисков: пункт, риск, серьёзность, предложение и норма</li>
            <li className="flex gap-3"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-success" />Проверки сохраняются в кабинете и в истории ИИ-помощника</li>
          </ul>
          <AICheckWarning />
          {lawyer && (
            <section className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-5 sm:p-6">
              <h2 className="flex items-center gap-2 font-display text-xl font-bold"><UserRound className="size-5 text-accent-text" aria-hidden />Проверка юристом</h2>
              <p className="text-text-2">Юрист прочитает документ сам и скажет, что в нём опасно и как это исправить. Стоимость он назовёт, когда увидит документ.</p>
              <SupportButton topic="lawyer" category="review" variant="secondary" className="self-start">Написать юристу</SupportButton>
            </section>
          )}
        </div>
        <CheckUpload />
      </div>
    </div>
  );
}
