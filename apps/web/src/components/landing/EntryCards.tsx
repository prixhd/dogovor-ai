"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { ArrowRight, FileSearch, FileText, Search, Sparkles, Upload } from "lucide-react";
import type { TemplateSummary } from "@/lib/catalog";
import { cn } from "@/lib/cn";
import { aiQuestionHref } from "@/lib/sections";
import { plural } from "@/lib/heroSheet";

const aiExamples = ["Какой максимальный испытательный срок?", "Сколько дней отпуска положено?"];
const chipTone: Record<string, string> = {
  labor: "bg-[#e3e8ff] text-[#3048c9] dark:bg-[#1d2340] dark:text-[#a9b8ff]",
  services: "bg-[#ece4ff] text-[#5b3bc4] dark:bg-[#271f3d] dark:text-[#c3b1ff]",
  realty: "bg-[#dcf3e9] text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]",
  sale: "bg-[#fbeccb] text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]",
  finance: "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
  power: "bg-surface-2 text-text",
  gift: "bg-[#ece4ff] text-[#5b3bc4] dark:bg-[#271f3d] dark:text-[#c3b1ff]",
  claims: "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
  docs: "bg-surface-2 text-text",
};

/**
 * First screen (brief): templates, AI and contract check together, as one
 * panel of three rows beside the live sheet.
 */
export function EntryCards({ templates }: { templates: TemplateSummary[] }) {
  const router = useRouter();
  const [q, setQ] = useState("");
  const [ask, setAsk] = useState("");
  return (
    <div className="flex flex-col divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface shadow-soft">
      {/* Templates */}
      <section data-testid="entry-templates" aria-labelledby="entry-templates-title" className="flex flex-col gap-3 p-5">
        <h2 id="entry-templates-title" className="flex items-center gap-2 font-display text-base font-bold">
          <FileText className="size-4 text-accent" aria-hidden />Составить по шаблону
        </h2>
        <form role="search" onSubmit={(e) => { e.preventDefault(); router.push(`/catalog${q.trim() ? `?q=${encodeURIComponent(q.trim())}` : ""}`); }} className="flex h-11 items-center gap-2 rounded-full border border-line bg-bg pl-4 pr-1 focus-within:border-ai focus-within:ring-4 focus-within:ring-ai/15">
          <Search className="size-4 shrink-0 text-text-2" aria-hidden />
          <label htmlFor="hero-q" className="sr-only">Какой документ нужен?</label>
          <input id="hero-q" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Какой документ нужен?" autoComplete="off" className="min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-text-2/80" />
          <button type="submit" aria-label="Найти" className="grid size-9 shrink-0 place-items-center rounded-full bg-accent text-accent-ink hover:bg-accent-hover"><ArrowRight className="size-4" /></button>
        </form>
        <ul className="flex flex-wrap gap-1.5" aria-label="Популярные документы">
          {templates.slice(0, 6).map((t) => (
            <li key={t.slug}>
              <Link href={`/c/${t.slug}`} className={cn("inline-flex h-7 items-center rounded-full px-2.5 text-[13px] font-semibold hover:underline", chipTone[t.category] ?? chipTone.power)}>
                {t.title}
              </Link>
            </li>
          ))}
        </ul>
        <Link href="/catalog" className="self-start text-sm font-medium text-accent hover:underline">
          {templates.length ? `Весь каталог: ${templates.length} ${plural(templates.length, "документ", "документа", "документов")}` : "Весь каталог"}
        </Link>
      </section>

      {/* AI */}
      <section data-testid="entry-ai" aria-labelledby="entry-ai-title" className="flex flex-col gap-3 bg-ai-soft/50 p-5">
        <h2 id="entry-ai-title" className="flex items-center gap-2 font-display text-base font-bold">
          <Sparkles className="size-4 text-ai-strong" aria-hidden />Спросить ИИ о нормах
        </h2>
        <form onSubmit={(e) => { e.preventDefault(); router.push(aiQuestionHref(ask)); }} className="flex flex-col gap-2 sm:flex-row sm:items-start">
          <label htmlFor="hero-ai" className="sr-only">Вопрос ИИ-помощнику</label>
          <textarea id="hero-ai" value={ask} onChange={(e) => setAsk(e.target.value)} rows={1} maxLength={1000} placeholder="Вопрос по ТК или ГК РФ" onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); router.push(aiQuestionHref(ask)); } }} className="min-h-11 flex-1 resize-none rounded-2xl border border-line bg-surface px-4 py-2.5 text-[15px] text-text outline-none [field-sizing:content] placeholder:text-text-2 focus:border-ai focus:ring-4 focus:ring-ai/15" />
          <button type="submit" className="inline-flex h-11 shrink-0 items-center justify-center rounded-full bg-ai-strong px-5 text-sm font-semibold text-surface hover:brightness-110">Спросить ИИ</button>
        </form>
        <p className="text-[13px] text-text-2">
          Например:{" "}
          {aiExamples.map((x, i) => (
            <span key={x}>{i > 0 && " или "}<Link href={aiQuestionHref(x)} className="underline decoration-line underline-offset-2 hover:text-ai-strong">{x.toLowerCase()}</Link></span>
          ))}
        </p>
      </section>

      {/* Contract check */}
      <section data-testid="entry-check" aria-labelledby="entry-check-title" className="flex flex-wrap items-center justify-between gap-3 p-5">
        <div>
          <h2 id="entry-check-title" className="flex items-center gap-2 font-display text-base font-bold">
            <FileSearch className="size-4" aria-hidden />Проверить готовый договор
          </h2>
          <p className="mt-0.5 text-[13px] text-text-2">ИИ найдёт рискованные условия. DOCX или PDF.</p>
        </div>
        <Link href="/check" className="inline-flex h-10 items-center gap-2 rounded-full border border-line px-4 text-sm font-semibold hover:border-accent/60 hover:text-accent">
          <Upload className="size-4" aria-hidden />Загрузить договор
        </Link>
      </section>
    </div>
  );
}
