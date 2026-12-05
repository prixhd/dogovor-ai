"use client";

import { useEffect, useRef } from "react";
import Link from "next/link";
import { ArrowUpRight, Globe } from "lucide-react";
import { Tag } from "@/components/ui/Card";
import type { TemplateSummary } from "@/lib/catalog";
import { sitePack } from "@/lib/sitePack";

/**
 * «Набор для сайта» (client's edits, п. 4). Full block under the «Для сайтов»
 * category: the pack's documents in filling order. In the general list a
 * compact plaque leads to that category. Only documents present in the catalog
 * are shown, so the block never links to a template that does not exist.
 */
export function SitePack({ templates, compact, onOpen, focus }: { templates: TemplateSummary[]; compact?: boolean; onOpen?: () => void; focus?: boolean }) {
  const docs = sitePack(templates);
  const title = useRef<HTMLHeadingElement>(null);
  // Opened from the plaque: its button is gone, so the focus moves here.
  useEffect(() => {
    if (focus) title.current?.focus();
  }, [focus]);
  if (docs.length === 0) return null;
  const icon = <span className="grid size-11 shrink-0 place-items-center rounded-2xl bg-surface-2 text-text"><Globe className="size-5" aria-hidden /></span>;
  if (compact) {
    return (
      <div data-testid="site-pack" className="flex flex-col gap-3 rounded-3xl border border-line bg-surface px-5 py-4 sm:flex-row sm:items-center sm:gap-5 sm:px-6">
        <span className="hidden sm:block">{icon}</span>
        <div className="min-w-0 flex-1">
          <p className="font-display text-lg font-bold leading-snug">Набор для сайта</p>
          <p className="text-sm text-text-2">{docs.map((d) => d.title).join(", ")}: заполните по порядку, реквизиты можно сохранить карточкой и подставить в следующие документы.</p>
        </div>
        <button type="button" onClick={onOpen} className="inline-flex h-11 shrink-0 items-center justify-center rounded-full border border-line-strong px-5 text-sm font-semibold transition-colors hover:bg-surface-2">
          Открыть набор
        </button>
      </div>
    );
  }
  return (
    <section data-testid="site-pack" aria-labelledby="site-pack-title" className="rounded-3xl border border-line bg-surface p-5 sm:p-6">
      <div className="flex items-start gap-4">
        <span className="hidden sm:block">{icon}</span>
        <div className="min-w-0 flex-1">
          <div className="flex flex-wrap items-center gap-2">
            <h2 id="site-pack-title" ref={title} tabIndex={-1} className="font-display text-xl font-bold outline-none">Набор для сайта</h2>
            <Tag tone="amber">Черновики</Tag>
          </div>
          <p className="mt-1 text-sm text-text-2">Заполните документы по порядку. Сохраните реквизиты карточкой в первом документе — в следующих выберите её во вкладке «По карточке». Тексты пока не проверены юристом: перед публикацией на сайте покажите их специалисту.</p>
        </div>
      </div>
      <ol className="mt-4 grid gap-3 sm:grid-cols-2">
        {docs.map((d, i) => (
          <li key={d.slug}>
            <Link href={`/c/${d.slug}`} className="group flex h-full items-center gap-3 rounded-2xl border border-line p-4 transition-shadow hover:shadow-lift">
              <span className="grid size-8 shrink-0 place-items-center rounded-full bg-surface-2 text-sm font-bold">{i + 1}</span>
              <span className="min-w-0 flex-1 font-medium">{d.title}</span>
              <ArrowUpRight className="size-5 text-text-2 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-accent" aria-hidden />
            </Link>
          </li>
        ))}
      </ol>
    </section>
  );
}
