"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useState } from "react";
import { Calculator, FileSearch, FileText, Sparkles } from "lucide-react";
import { passQuestion } from "@/lib/aiQuestion";
import { plural } from "@/lib/heroSheet";
import { FeatureCard, FeatureGrid } from "@/components/ui/FeatureCard";

/**
 * The first screen's main action: the visitor tells what happened, the AI
 * answers by the law and suggests a catalog document (then fills it in from
 * the same story). The story goes to the AI section through sessionStorage.
 */
export function HeroAsk({ count }: { count: number }) {
  const router = useRouter();
  const [story, setStory] = useState("");
  const go = () => {
    passQuestion(story);
    router.push("/ai");
  };
  return (
    <div data-testid="hero-ask" className="flex flex-col gap-3">
      <form onSubmit={(e) => { e.preventDefault(); go(); }} className="flex flex-col gap-2 rounded-3xl border border-line-strong bg-surface p-2 shadow-soft focus-within:border-accent/60 focus-within:ring-4 focus-within:ring-accent/10 sm:flex-row sm:items-end">
        <label htmlFor="hero-story" className="sr-only">Расскажите, что случилось</label>
        <textarea
          id="hero-story"
          value={story}
          onChange={(e) => setStory(e.target.value)}
          onKeyDown={(e) => { if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) { e.preventDefault(); go(); } }}
          rows={1}
          maxLength={1000}
          placeholder="Например: покупатель не оплатил поставку на 250 000 ₽, срок давно прошёл"
          className="min-h-12 min-w-0 flex-1 resize-none bg-transparent px-3 py-3 text-base leading-6 text-text outline-none [field-sizing:content] placeholder:text-text-2 max-sm:min-h-[72px]"
        />
        <button type="submit" className="inline-flex h-12 shrink-0 items-center justify-center gap-2 rounded-full bg-accent px-6 text-ui font-semibold text-accent-ink hover:bg-accent-hover">
          <Sparkles className="size-4" aria-hidden />Подобрать документ
        </button>
      </form>
      <p className="px-1 text-sm text-text-2">
        Знаете, какой документ нужен?{" "}
        <Link href="/catalog" className="font-medium text-accent-text hover:underline">
          {count ? `Каталог: ${count} ${plural(count, "документ", "документа", "документов")}` : "Каталог документов"}
        </Link>
      </p>
    </div>
  );
}

const entries = [
  { id: "entry-templates", href: "/catalog", Icon: FileText, title: "Составить по шаблону", text: "Анкета по шагам, документ собирается на глазах. Скачивание в Word." },
  { id: "entry-check", href: "/check", Icon: FileSearch, title: "Проверить готовый договор", text: "Загрузите DOCX или PDF, и ИИ найдёт рискованные условия." },
  { id: "entry-calc", href: "/calculator", Icon: Calculator, title: "Рассчитать проценты", text: "Проценты за просрочку по ст. 395 ГК РФ с учётом ключевых ставок Банка России." },
] as const;

/** The three ways to work with the service, as feature cards that are links. */
export function EntryStrip() {
  return (
    <FeatureGrid as="nav" aria-labelledby="entry-title" className="md:grid-cols-3">
      {/* Keeps the heading levels in order (h1, then h2, then the cards' h3). */}
      <h2 id="entry-title" className="sr-only">Что можно сделать</h2>
      {entries.map(({ id, href, Icon, title, text }) => (
        <FeatureCard key={id} data-testid={id} href={href} icon={<Icon />} title={title}>{text}</FeatureCard>
      ))}
    </FeatureGrid>
  );
}
