"use client";

import { ArrowUp, Sparkles } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { ChatThread, type ThreadItem } from "./ChatThread";
import { streamChat } from "@/lib/ai";
import { api } from "@/lib/api";
import { cn } from "@/lib/cn";

const examples = ["Какой максимальный испытательный срок?", "Нужно ли заверять доверенность у нотариуса?", "Можно ли не указывать срок в договоре займа?"];

type Props = {
  /** Sent once (home page link). */
  initialQuestion?: string;
  /** A saved dialog from history to continue (signed-in users). */
  conversation?: { id: string; items: ThreadItem[] } | null;
  /** Called when the server assigns or keeps the conversation id. */
  onConversation?: (id: string) => void;
  tall?: boolean;
};

/**
 * Public AI chat (the /ai section) with a visible daily quota counter. For
 * signed-in users the server keeps the dialog in history and returns its id,
 * which the next questions carry so they land in the same conversation.
 */
export function PublicChat({ initialQuestion, conversation, onConversation, tall }: Props = {}) {
  const [items, setItems] = useState<ThreadItem[]>(conversation?.items ?? []);
  const convId = useRef<string | undefined>(conversation?.id);
  const [input, setInput] = useState("");
  const [busy, setBusy] = useState(false);
  const [quota, setQuota] = useState<{ remaining: number; limit: number } | null>(null);
  const [error, setError] = useState("");
  const scroller = useRef<HTMLDivElement>(null);
  // While an answer is typed out, keep the bottom in view unless the user
  // scrolled up to read something.
  const follow = useCallback(() => {
    const el = scroller.current;
    if (el && el.scrollHeight - el.scrollTop - el.clientHeight < 160) el.scrollTop = el.scrollHeight;
  }, []);
  const asked = useRef(false);
  const field = useRef<HTMLTextAreaElement>(null);

  // Grow the input with its text (capped by max-h-32), e.g. for a prefilled
  // question; also after a resize or when the placeholder changes.
  const fitField = useCallback(() => {
    const el = field.current;
    if (!el) return;
    el.style.height = "auto";
    el.style.height = `${el.scrollHeight}px`;
  }, []);
  useEffect(fitField, [input, quota, fitField]);
  useEffect(() => {
    window.addEventListener("resize", fitField);
    return () => window.removeEventListener("resize", fitField);
  }, [fitField]);

  useEffect(() => {
    api<{ remaining: number; limit: number }>("/ai/quota").then(setQuota).catch(() => {});
  }, []);
  useEffect(() => {
    // A new message scrolls to the bottom; streamed text only follows when the
    // user is already near it (see follow).
    scroller.current?.scrollTo({ top: scroller.current.scrollHeight, behavior: "smooth" });
  }, [items.length]);

  const send = async (text: string) => {
    const q = text.trim();
    if (!q || busy) return;
    setError("");
    setInput("");
    const history = [...items.filter((m) => !m.pending).map(({ role, content }) => ({ role, content })), { role: "user" as const, content: q }];
    setItems([...history, { role: "assistant", content: "", pending: true }]);
    setBusy(true);
    try {
      await streamChat({ messages: history.slice(-6), conversationId: convId.current }, {
        onDelta: (t) => setItems((xs) => xs.map((m, i) => (i === xs.length - 1 ? { ...m, content: m.content + t } : m))),
        onReplace: (t) => setItems((xs) => xs.map((m, i) => (i === xs.length - 1 ? { ...m, content: t } : m))),
        onDone: (d) => {
          setItems((xs) => xs.map((m, i) => (i === xs.length - 1 ? { ...m, pending: false, citations: d.citations, suggest: d.suggest } : m)));
          setQuota({ remaining: d.remaining, limit: d.limit });
          if (d.conversationId) {
            convId.current = d.conversationId;
            onConversation?.(d.conversationId);
          }
        },
      });
    } catch (e) {
      setItems((xs) => xs.slice(0, -1));
      setError(e instanceof Error ? e.message : "Ошибка");
      api<{ remaining: number; limit: number }>("/ai/quota").then(setQuota).catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  // A question passed from the home page is sent once (the ref survives the
  // double effect run of React StrictMode in development).
  useEffect(() => {
    if (!initialQuestion?.trim() || asked.current) return;
    asked.current = true;
    // Drop ?q= at once (no server round trip, so no race with the user
    // navigating away). Back may still restore the old props from the Next
    // router cache, so a question already sent from this tab is only put into
    // the input, never sent twice.
    window.history.replaceState(null, "", window.location.pathname);
    const key = `ai-asked:${initialQuestion.trim()}`;
    let seen = false;
    try {
      // The guard expires after 10 minutes: asking the same again later works.
      seen = Date.now() - Number(sessionStorage.getItem(key) ?? 0) < 10 * 60 * 1000;
      sessionStorage.setItem(key, String(Date.now()));
    } catch {
      /* storage blocked: send as usual */
    }
    if (seen) setInput(initialQuestion);
    else send(initialQuestion);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialQuestion]);

  const out = quota?.remaining === 0;
  return (
    <div className={cn("flex flex-col overflow-hidden rounded-3xl border border-line bg-surface text-text shadow-lift", tall ? "h-[calc(100dvh-220px)] min-h-[480px]" : "h-[520px]")}>
      <div className="flex items-center justify-between border-b border-line px-5 py-4">
        <div className="flex items-center gap-2.5">
          <span className="grid size-8 place-items-center rounded-full bg-ai-strong text-surface"><Sparkles className="size-4" /></span>
          <div>
            <p className="text-sm font-semibold">Юридический ИИ-помощник</p>
            <p className="text-xs text-text-2">Трудовой и Гражданский кодексы</p>
          </div>
        </div>
        {quota && (
          <span className={cn("rounded-full px-3 py-1 text-xs font-semibold", out ? "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]" : "bg-ai-soft text-ai-strong")} data-testid="ai-quota">
            Осталось {quota.remaining} из {quota.limit} бесплатных вопросов
          </span>
        )}
      </div>
      <div ref={scroller} className="flex-1 overflow-y-auto px-5 py-5">
        {items.length === 0 ? (
          <div className="flex h-full flex-col justify-end gap-2">
            <p className="mb-2 text-sm text-text-2">Попробуйте спросить:</p>
            {examples.map((e) => (
              <button key={e} onClick={() => send(e)} disabled={busy || out} className="self-start rounded-2xl border border-line px-4 py-2.5 text-left text-[15px] transition-colors hover:border-ai/60 hover:bg-ai-soft disabled:opacity-50">
                {e}
              </button>
            ))}
          </div>
        ) : (
          <ChatThread items={items} onGrow={follow} />
        )}
      </div>
      {error && <p role="alert" className="mx-5 mb-2 rounded-xl px-3 py-2 text-sm bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]">{error}</p>}
      <form
        onSubmit={(e) => {
          e.preventDefault();
          send(input);
        }}
        className="flex items-end gap-2 border-t border-line p-3"
      >
        <label htmlFor="ai-chat-input" className="sr-only">Вопрос ИИ-помощнику</label>
        <textarea
          ref={field}
          id="ai-chat-input"
          value={input}
          onChange={(e) => setInput(e.target.value)}
          onInput={(e) => setInput((e.target as HTMLTextAreaElement).value)}
          onKeyDown={(e) => {
            if (e.key === "Enter" && !e.shiftKey) {
              e.preventDefault();
              send(input);
            }
          }}
          rows={1}
          maxLength={1000}
          disabled={out}
          placeholder={out ? "Лимит на сегодня исчерпан. Войдите, чтобы получить больше вопросов" : "Опишите ситуацию или задайте вопрос"}
          className="max-h-32 min-h-11 flex-1 resize-none overflow-y-auto rounded-2xl bg-surface-2 px-4 py-2.5 text-[15px] text-text outline-none placeholder:text-text-2 focus:ring-2 focus:ring-ai/40"
        />
        <button type="submit" disabled={busy || !input.trim() || out} aria-label="Отправить" className="grid size-11 shrink-0 place-items-center rounded-full bg-ai-strong text-surface transition hover:brightness-110 disabled:opacity-40">
          <ArrowUp className="size-5" />
        </button>
      </form>
    </div>
  );
}
