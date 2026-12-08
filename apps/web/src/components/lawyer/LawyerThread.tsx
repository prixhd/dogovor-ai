"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Send } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { cn } from "@/lib/cn";
import { ApiError } from "@/lib/api";
import { getRequest, LAWYER_POLL_MS, sendMessage, statusLabel, type LawyerMessage, type LawyerRequest } from "@/lib/lawyer";

const sameJSON = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);
const time = (iso: string) => new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** The conversation of one request: messages and a reply box. Polls while
 *  mounted and the tab is visible. `onGone`: the request was deleted (in
 *  another tab, say); without it the 404 shows as an error. */
export function LawyerThread({ requestId, pollMs = LAWYER_POLL_MS, className, onGone }: { requestId: string; pollMs?: number; className?: string; onGone?: () => void }) {
  const [req, setReq] = useState<LawyerRequest | null>(null);
  const [msgs, setMsgs] = useState<LawyerMessage[]>([]);
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const end = useRef<HTMLDivElement>(null);

  const load = useCallback(async () => {
    try {
      const r = await getRequest(requestId);
      // A poll that brings nothing new keeps the old state: no re-render.
      setReq((old) => (sameJSON(old, r.request) ? old : r.request));
      setMsgs((old) => (sameJSON(old, r.messages) ? old : r.messages));
      setError("");
    } catch (e) {
      if (onGone && e instanceof ApiError && e.status === 404) return onGone();
      setError(e instanceof Error ? e.message : "Не удалось загрузить переписку");
    }
  }, [requestId, onGone]);

  useEffect(() => {
    void load();
    const t = window.setInterval(() => {
      if (document.visibilityState === "visible") void load();
    }, pollMs);
    return () => window.clearInterval(t);
  }, [load, pollMs]);

  // Braces matter: Chrome's scrollIntoView returns a promise, and an effect
  // may only return a clean-up function.
  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [msgs.length]);

  const send = async () => {
    if (!text.trim() || busy) return;
    setBusy(true);
    try {
      await sendMessage(requestId, text);
      setText("");
      await load();
    } catch (e) {
      if (onGone && e instanceof ApiError && e.status === 404) return onGone();
      setError(e instanceof Error ? e.message : "Не удалось отправить");
    } finally {
      setBusy(false);
    }
  };

  // Requests about the site are answered by support, not the lawyer.
  const site = req?.topic === "support";
  const staff = site ? "Поддержка" : "Юрист";

  return (
    <div className={cn("flex min-h-0 flex-col gap-3", className)} data-testid="lawyer-thread">
      {req && <p className="text-caption text-text-2">{statusLabel(req)}</p>}
      <div className="flex min-h-0 flex-1 flex-col gap-2 overflow-y-auto" aria-live="polite">
        {msgs.length === 0 && <p className="text-caption text-text-2">{site ? "Сообщений пока нет. Ответ появится здесь." : "Сообщений пока нет. Юрист видит документ и ответит здесь."}</p>}
        {msgs.map((m, i) => (
          <div key={m.id ?? i} className={cn("max-w-[85%] whitespace-pre-wrap rounded-2xl px-3 py-2 text-sm", m.author === "user" ? "self-end bg-accent/10" : "self-start bg-surface-2")}>
            <span className="sr-only">{m.author === "user" ? "Вы:" : `${staff}:`}</span>
            {m.text}
            <span className="mt-1 block text-[11px] text-text-2">{m.author === "staff" ? `${staff} · ` : ""}{time(m.createdAt)}</span>
          </div>
        ))}
        <div ref={end} />
      </div>
      {error && <p role="alert" className="text-caption text-danger">{error}</p>}
      <div className="flex items-end gap-2">
        <label className="sr-only" htmlFor={`reply-${requestId}`}>{site ? "Сообщение" : "Сообщение юристу"}</label>
        <textarea
          id={`reply-${requestId}`}
          value={text}
          onChange={(e) => setText(e.target.value.slice(0, 2000))}
          rows={2}
          placeholder={site ? "Напишите сообщение" : "Напишите юристу"}
          className="min-h-11 flex-1 resize-none rounded-xl border border-line bg-bg px-3 py-2 text-sm outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10"
        />
        <Button onClick={send} disabled={busy || !text.trim()} aria-label="Отправить сообщение">
          <Send className="size-4" />
        </Button>
      </div>
    </div>
  );
}
