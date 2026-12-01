"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Clock, FileText, ShieldAlert, ShieldCheck, Sparkles } from "lucide-react";
import type { ChatMessage, Citation, Suggestion } from "@/lib/ai";
import { handoffText, saveHandoff } from "@/lib/aiHandoff";
import { cn } from "@/lib/cn";
import { nextShown } from "@/lib/typewriter";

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
          <p className="text-sm font-semibold text-ai-strong">Подходящий документ</p>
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
        Составить документ
      </Link>
    </div>
  );
}

function prefersReducedMotion(): boolean {
  return typeof window !== "undefined" && window.matchMedia?.("(prefers-reduced-motion: reduce)").matches;
}

/** «Думаю над ответом» with three breathing dots, until the first words. */
function Thinking() {
  return (
    <p className="flex items-center gap-2 py-1 text-[15px] text-text-2" data-testid="ai-thinking">
      <span className="thinking-dots" aria-hidden><i /><i /><i /></span>
      Думаю над ответом
    </p>
  );
}

/**
 * An assistant answer. One that arrives while the user watches is typed out
 * evenly (the model sends text in bursts); its citations and the suggested
 * document appear once the text is out. Answers from history show at once.
 */
function AssistantMessage({ m, items, i, onGrow }: { m: ThreadItem; items: ThreadItem[]; i: number; onGrow?: () => void }) {
  // arrived: the answer came while the user watched (announced once, whole);
  // live: it is also typed out (not under reduced motion).
  const [arrived] = useState(() => !!m.pending);
  const [live] = useState(() => arrived && !prefersReducedMotion());
  const [shown, setShown] = useState(() => (live ? 0 : m.content.length));
  const total = m.content.length;
  const target = useRef(total);
  target.current = total;
  const lastFrame = useRef(0);

  useEffect(() => {
    if (!live) return;
    if (shown > total) {
      setShown(total); // the answer was replaced by a shorter one (refusal)
      return;
    }
    if (shown === total) {
      lastFrame.current = 0; // idle: the next burst starts with a normal frame
      return;
    }
    // Frame times come from requestAnimationFrame only: mixing them with
    // performance.now() gives zero or negative steps.
    const raf = requestAnimationFrame((now) => {
      const dt = lastFrame.current ? now - lastFrame.current : 16;
      lastFrame.current = now;
      setShown((s) => nextShown(s, target.current, dt));
    });
    return () => cancelAnimationFrame(raf);
  }, [live, shown, total]);

  useEffect(() => {
    if (live) onGrow?.();
  }, [live, shown, onGrow]);

  const typing = live && (!!m.pending || shown < total);
  const text = live ? m.content.slice(0, shown) : m.content;
  return (
    <div className="flex max-w-[95%] gap-3">
      <span className="mt-0.5 grid size-7 shrink-0 place-items-center rounded-full bg-ai-strong text-surface"><Sparkles className="size-3.5" /></span>
      <div className="flex min-w-0 flex-col gap-2">
        {m.pending && total === 0 ? (
          <Thinking />
        ) : (
          <>
            {/* An answer that arrived now is read out once, whole, from the
                sr-only copy; the visible text keeps changing and stays hidden. */}
            <p data-testid="ai-answer" className="whitespace-pre-wrap text-[15px] leading-relaxed" aria-hidden={arrived || undefined}>
              {text}
              {typing && <span className="typing-caret" aria-hidden />}
            </p>
            {arrived && <span className="sr-only">{m.pending ? "ИИ печатает ответ" : m.content}</span>}
          </>
        )}
        {!typing && !!m.citations?.length && (
          <div className={cn("flex flex-wrap gap-1.5", live && "animate-fade")}>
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
                {!c.verified && ", не подтверждено"}
              </span>
            ))}
          </div>
        )}
        {m.suggest && !typing && (
          <div className={cn(live && "animate-fade")}><SuggestCard s={m.suggest} items={items.slice(0, i + 1)} /></div>
        )}
      </div>
    </div>
  );
}

/** Renders a chat transcript with citation chips under assistant answers. */
export function ChatThread({ items, onGrow }: { items: ThreadItem[]; onGrow?: () => void }) {
  return (
    <div className="flex flex-col gap-4" aria-live="polite">
      {items.map((m, i) =>
        m.role === "user" ? (
          <div key={i} className="max-w-[85%] self-end rounded-2xl rounded-br-md bg-surface-2 px-4 py-2.5 text-[15px] animate-fade">{m.content}</div>
        ) : (
          <AssistantMessage key={i} m={m} items={items} i={i} onGrow={onGrow} />
        ),
      )}
    </div>
  );
}
