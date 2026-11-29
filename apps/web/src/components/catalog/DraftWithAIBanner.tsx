import Link from "next/link";
import { ArrowRight, Sparkles } from "lucide-react";
import { aiDraftHref } from "@/lib/sections";

/**
 * Banner at the top of the catalog (brief: «Не нашли нужный документ? ИИ
 * поможет вам её составить», must be visible). Leads to the AI section in the
 * draft mode with the current search text. Its text does not depend on the
 * query, so the search field below does not jump while the user types.
 */
export function DraftWithAIBanner({ query }: { query: string }) {
  return (
    <div className="flex flex-col gap-3 rounded-3xl border border-ai/30 bg-ai/10 px-5 py-4 sm:flex-row sm:items-center sm:gap-5 sm:px-6" data-testid="draft-banner">
      <span className="hidden size-11 shrink-0 place-items-center rounded-2xl bg-ai-strong text-surface sm:grid"><Sparkles className="size-5" aria-hidden /></span>
      <div className="min-w-0 flex-1">
        <p className="font-display text-lg font-bold leading-snug">Не нашли нужный документ?</p>
        <p className="text-sm text-text">ИИ поможет его составить: опишите, что нужно, и помощник подскажет, какой документ подойдёт.</p>
      </div>
      <Link href={aiDraftHref(query)} data-testid="draft-with-ai" className="inline-flex h-11 shrink-0 items-center justify-center gap-2 rounded-full bg-ai-strong px-5 text-sm font-semibold text-surface transition-opacity hover:opacity-90">
        Составить с ИИ<ArrowRight className="size-4" aria-hidden />
      </Link>
    </div>
  );
}
