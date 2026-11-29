"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { ArrowRight, FileSearch, FileText, Search, Sparkles, Upload } from "lucide-react";
import type { TemplateSummary } from "@/lib/catalog";
import { cn } from "@/lib/cn";
import { aiQuestionHref } from "@/lib/sections";

const aiExamples = ["Какой максимальный испытательный срок?", "Сколько дней отпуска положено?"];
const chipTone: Record<string, string> = {
  labor: "bg-[#e3e8ff] text-[#3048c9] dark:bg-[#1d2340] dark:text-[#a9b8ff]",
  services: "bg-[#ece4ff] text-[#5b3bc4] dark:bg-[#271f3d] dark:text-[#c3b1ff]",
  realty: "bg-[#dcf3e9] text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]",
  sale: "bg-[#fbeccb] text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]",
  finance: "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
  power: "bg-surface-2 text-text",
};

/** First screen: templates, AI and contract check side by side (brief). */
export function EntryCards({ templates }: { templates: TemplateSummary[] }) {
  const router = useRouter();
  const [q, setQ] = useState("");
  const [ask, setAsk] = useState("");
  return (
    <div className="grid gap-4 lg:grid-cols-[1.25fr_1fr_1fr]">
      {/* Templates */}
      <section data-testid="entry-templates" aria-labelledby="entry-templates-title" className="flex flex-col gap-4 rounded-3xl border border-line bg-surface p-5 shadow-soft sm:p-6">
        <header className="flex items-center gap-3">
          <span className="grid size-10 place-items-center rounded-xl bg-accent text-accent-ink"><FileText className="size-5" /></span>
          <h2 id="entry-templates-title" className="font-display text-lg font-bold">Шаблоны документов</h2>
        </header>
        <form role="search" onSubmit={(e) => { e.preventDefault(); router.push(`/catalog${q.trim() ? `?q=${encodeURIComponent(q.trim())}` : ""}`); }} className="flex h-12 items-center gap-2 rounded-full border border-line bg-bg pl-4 pr-1.5 focus-within:border-ai focus-within:ring-4 focus-within:ring-ai/15">
          <Search className="size-4 shrink-0 text-text-2" aria-hidden />
          <label htmlFor="hero-q" className="sr-only">Какой документ нужен?</label>
          <input id="hero-q" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Какой документ нужен?" autoComplete="off" className="min-w-0 flex-1 bg-transparent text-[15px] outline-none placeholder:text-text-2/80" />
          <button type="submit" aria-label="Найти" className="grid size-9 shrink-0 place-items-center rounded-full bg-accent text-accent-ink hover:bg-accent-hover"><ArrowRight className="size-4" /></button>
        </form>
        <ul className="flex flex-wrap gap-2" aria-label="Популярные документы">
          {templates.slice(0, 6).map((t) => (
            <li key={t.slug}>
              <Link href={`/c/${t.slug}`} className={cn("inline-flex h-8 items-center rounded-full px-3 text-[13px] font-semibold transition-transform hover:-translate-y-0.5", chipTone[t.category] ?? chipTone.power)}>
                {t.title}
              </Link>
            </li>
          ))}
        </ul>
        <Link href="/catalog" className="mt-auto inline-flex items-center gap-1.5 text-sm font-medium text-accent hover:underline">
          Весь каталог{templates.length ? ` · ${templates.length}` : ""} <ArrowRight className="size-4" />
        </Link>
      </section>

      {/* AI */}
      <section data-testid="entry-ai" aria-labelledby="entry-ai-title" className="flex flex-col gap-4 rounded-3xl border border-ai/25 bg-ai-soft/60 p-5 shadow-soft sm:p-6">
        <header className="flex items-center gap-3">
          <span className="grid size-10 place-items-center rounded-xl bg-ai-strong text-surface"><Sparkles className="size-5" /></span>
          <h2 id="entry-ai-title" className="font-display text-lg font-bold">ИИ-помощник</h2>
        </header>
        <form onSubmit={(e) => { e.preventDefault(); router.push(aiQuestionHref(ask)); }} className="flex flex-col gap-2">
          <label htmlFor="hero-ai" className="sr-only">Вопрос ИИ-помощнику</label>
          <textarea id="hero-ai" value={ask} onChange={(e) => setAsk(e.target.value)} rows={2} maxLength={1000} placeholder="Задайте вопрос по ТК или ГК РФ" onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); router.push(aiQuestionHref(ask)); } }} className="resize-none rounded-2xl border border-line bg-surface px-4 py-3 text-[15px] text-text outline-none placeholder:text-text-2 focus:border-ai focus:ring-4 focus:ring-ai/15" />
          <button type="submit" className="inline-flex h-10 items-center justify-center gap-2 rounded-full bg-ai-strong text-sm font-semibold text-surface hover:brightness-110">Спросить ИИ <ArrowRight className="size-4" /></button>
        </form>
        <ul className="flex flex-col gap-1.5">
          {aiExamples.map((x) => (
            <li key={x}><Link href={aiQuestionHref(x)} className="text-[13px] text-text-2 hover:text-ai-strong">{x}</Link></li>
          ))}
        </ul>
        <p className="mt-auto text-xs text-text-2">Ответы со ссылками на статьи из базы норм</p>
      </section>

      {/* Contract check */}
      <section data-testid="entry-check" aria-labelledby="entry-check-title" className="flex flex-col gap-4 rounded-3xl border border-line bg-surface p-5 shadow-soft sm:p-6">
        <header className="flex items-center gap-3">
          <span className="grid size-10 place-items-center rounded-xl bg-surface-2"><FileSearch className="size-5" /></span>
          <h2 id="entry-check-title" className="font-display text-lg font-bold">Проверка договора</h2>
          <span className="ml-auto rounded-full bg-[#fbeccb] px-2.5 py-0.5 text-[11px] font-semibold text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]">скоро</span>
        </header>
        <Link href="/check" className="group flex flex-1 flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed border-line px-4 py-6 text-center transition-colors hover:border-accent/60 hover:bg-[#fde3df]/30 dark:hover:bg-[#3a1f1d]/30">
          <Upload className="size-6 text-text-2 group-hover:text-accent" />
          <span className="font-semibold">Загрузить договор</span>
          <span className="text-[13px] text-text-2">DOCX или PDF</span>
        </Link>
        <p className="text-[13px] text-text-2">ИИ найдёт рискованные условия: правки в договоре или таблица рисков.</p>
      </section>
    </div>
  );
}
