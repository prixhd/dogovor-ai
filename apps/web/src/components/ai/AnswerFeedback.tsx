"use client";

import { useState } from "react";
import { ThumbsDown, ThumbsUp } from "lucide-react";
import { api } from "@/lib/api";
import { cn } from "@/lib/cn";

const REASONS: { id: string; label: string }[] = [
  { id: "wrong", label: "Ошибка по существу" },
  { id: "no_norms", label: "Нет ссылок на закон" },
  { id: "refused", label: "Зря отказал" },
  { id: "unclear", label: "Непонятно" },
  { id: "other", label: "Другое" },
];

type State = "idle" | "reasons" | "sending" | "done" | "error";

/** 👍 / 👎 under an AI answer. Sends only the rating, a reason from a fixed
 *  list and the cited articles: no text of the dialogue (privacy). */
export function AnswerFeedback({ citations }: { citations: string[] }) {
  const [state, setState] = useState<State>("idle");

  const send = async (rating: 1 | -1, reason?: string) => {
    setState("sending");
    try {
      await api("/ai/feedback", { method: "POST", json: { task: "chat", rating, ...(reason ? { reason } : {}), citations } });
      setState("done");
    } catch {
      setState("error");
    }
  };

  if (state === "done") return <p className="text-xs text-text-2">Спасибо за оценку</p>;

  const btn = "grid size-7 place-items-center rounded-lg text-text-2 hover:bg-surface-2 hover:text-text disabled:opacity-50";
  return (
    <div className="flex flex-col gap-2">
      <div className="flex items-center gap-1">
        <button type="button" aria-label="Полезный ответ" title="Полезный ответ" className={btn} disabled={state === "sending"} onClick={() => send(1)}>
          <ThumbsUp className="size-3.5" />
        </button>
        <button
          type="button"
          aria-label="Бесполезный ответ"
          title="Бесполезный ответ"
          aria-expanded={state === "reasons"}
          className={cn(btn, state === "reasons" && "bg-surface-2 text-text")}
          disabled={state === "sending"}
          onClick={() => setState(state === "reasons" ? "idle" : "reasons")}
        >
          <ThumbsDown className="size-3.5" />
        </button>
        {state === "error" && <span role="alert" className="text-xs text-danger">Не удалось отправить оценку</span>}
      </div>
      {state === "reasons" && (
        <div className="flex flex-col gap-1.5 animate-fade">
          <p className="text-xs text-text-2">Что не так? Отправим только оценку, без текста переписки.</p>
          <div className="flex flex-wrap gap-1.5">
            {REASONS.map((r) => (
              <button key={r.id} type="button" onClick={() => send(-1, r.id)} className="rounded-full bg-surface-2 px-2.5 py-1 text-xs font-semibold text-text hover:brightness-95">
                {r.label}
              </button>
            ))}
          </div>
        </div>
      )}
    </div>
  );
}
