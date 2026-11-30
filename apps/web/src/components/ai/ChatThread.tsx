"use client";

import Link from "next/link";
import { useEffect } from "react";
import { ArrowRight, Clock, FileText, ShieldAlert, ShieldCheck, Sparkles } from "lucide-react";
import type { ChatMessage, Citation, Suggestion } from "@/lib/ai";
import { handoffText, saveHandoff } from "@/lib/aiHandoff";
import { cn } from "@/lib/cn";

export type ThreadItem = ChatMessage & { citations?: Citation[]; pending?: boolean; suggest?: Suggestion };

/** The document the AI suggested: one click to its constructor, with the
 *  user's story handed over for filling the questionnaire. */
function SuggestCard({ s, items }: { s: Suggestion; items: ThreadItem[] }) {
  const story = handoffText(items);
  // Saved when the card appears, not on click: a middle-click or "open in
  // new tab" also carries the story (the new tab copies sessionStorage).
  useEffect(() => saveHandoff(s.slug, story), [s.slug, story]);
  return (
    <div className="mt-1 flex flex-col gap-3 rounded-2xl border border-ai/30 bg-ai-soft p-4" data-testid="ai-suggest">
      <div className="flex items-start gap-3">
        <span className="grid size-11 shrink-0 place-items-center rounded-xl bg-ai text-surface"><FileText className="size-5" /></span>
        <div className="min-w-0 flex-1">
          <p className="text-xs font-semibold uppercase tracking-wide text-ai-strong">Подходящий документ</p>
          <p className="font-semibold leading-snug">{s.title}</p>
          <p className="mt-0.5 line-clamp-2 text-sm text-text-2">{s.description}</p>
          {s.minutes > 0 && <p className="mt-1 inline-flex items-center gap-1 text-xs text-text-2"><Clock className="size-3.5" />~{s.minutes} мин в конструкторе</p>}
        </div>
      </div>
      <Link
        href={`/c/${s.slug}?from=ai`}
        aria-label={`Составить документ: ${s.title}`}
        className="inline-flex h-10 items-center justify-center gap-1.5 self-start rounded-full bg-ai px-5 text-sm font-semibold text-surface hover:bg-ai-strong"
      >
        Составить документ <ArrowRight className="size-4" />
      </Link>
    </div>
  );
}

/** Renders a chat transcript with citation chips under assistant answers. */
export function ChatThread({ items }: { items: ThreadItem[] }) {
  return (
    <div className="flex flex-col gap-4" aria-live="polite">
      {items.map((m, i) =>
        m.role === "user" ? (
          <div key={i} className={cn("max-w-[85%] self-end rounded-2xl rounded-br-md px-4 py-2.5 text-[15px] bg-surface-2")}>{m.content}</div>
        ) : (
          <div key={i} className="flex max-w-[95%] gap-3">
            <span className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-full bg-ai-strong text-surface"><Sparkles className="size-3.5" /></span>
            <div className="flex min-w-0 flex-col gap-2">
              <p className="whitespace-pre-wrap text-[15px] leading-relaxed">
                {m.content}
                {m.pending && <span className="ml-0.5 inline-block h-4 w-1.5 animate-pulse rounded-sm bg-current align-middle opacity-60" />}
              </p>
              {!!m.citations?.length && (
                <div className="flex flex-wrap gap-1.5">
                  {m.citations.map((c) => (
                    <span
                      key={c.ref}
                      title={c.verified ? `${c.title}: есть в базе норм` : "Нормы нет в нашей базе: не подтверждено"}
                      className={cn(
                        "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold",
                        c.verified ? "bg-[#dcf3e9] text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]" : "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
                      )}
                    >
                      {c.verified ? <ShieldCheck className="size-3.5" /> : <ShieldAlert className="size-3.5" />}
                      {c.ref}
                      {!c.verified && " · не подтверждено"}
                    </span>
                  ))}
                </div>
              )}
              {m.suggest && !m.pending && <SuggestCard s={m.suggest} items={items.slice(0, i + 1)} />}
            </div>
          </div>
        ),
      )}
    </div>
  );
}
