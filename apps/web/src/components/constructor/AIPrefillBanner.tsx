"use client";

import { useEffect, useState } from "react";
import { Sparkles, X } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { clearHandoff, mergePrefill, peekHandoff } from "@/lib/aiHandoff";
import type { Data, Template } from "@/lib/template";

/**
 * Shown when the user came from the AI chat with this document suggested:
 * offers to fill the questionnaire from their story. Only empty fields and
 * defaults are filled; the user checks the result.
 */
export function AIPrefillBanner({ template: t, data, setData }: { template: Template; data: Data; setData: (update: (d: Data) => Data) => void }) {
  const toast = useToast();
  const [story, setStory] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    if (!new URLSearchParams(window.location.search).has("from")) return;
    const s = peekHandoff(t.slug);
    if (s) setStory(s);
  }, [t.slug]);

  if (!story) return null;

  const fill = async () => {
    setBusy(true);
    try {
      const r = await api<{ fields: Data; count: number }>("/ai/prefill", { method: "POST", json: { templateSlug: t.slug, text: story } });
      const fields = r.fields ?? {};
      // The state is merged as it is at that moment (the user may have typed
      // while the AI answered); the count for the message uses the latest render.
      const { filled } = mergePrefill(t, data, fields);
      setData((cur) => mergePrefill(t, cur, fields).data);
      if (filled.length) {
        toast(`Заполнено полей: ${filled.length}. Проверьте их и дополните остальное`, "success");
      } else {
        toast("В рассказе не нашлось данных для анкеты: заполните её вручную", "info");
      }
      clearHandoff(t.slug);
      setStory(null);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "ИИ сейчас недоступен. Заполните анкету вручную", "error");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section aria-label="Заполнение анкеты по рассказу из чата" className="flex flex-col gap-3 rounded-2xl border border-ai/30 bg-ai-soft p-4" data-testid="ai-prefill">
      <div className="flex items-start gap-3">
        <span className="grid size-9 shrink-0 place-items-center rounded-xl bg-ai text-surface"><Sparkles className="size-4" /></span>
        <div className="min-w-0 flex-1">
          <p className="font-semibold leading-snug">Заполнить анкету по вашему рассказу?</p>
          <p className="mt-0.5 line-clamp-2 text-sm text-text-2">«{story}»</p>
        </div>
        <button type="button" onClick={() => { clearHandoff(t.slug); setStory(null); }} aria-label="Не заполнять" className="rounded-lg p-1 text-text-2 hover:bg-surface hover:text-text"><X className="size-4" /></button>
      </div>
      <Button size="sm" onClick={fill} disabled={busy} className="self-start bg-ai text-surface hover:bg-ai-strong">
        {busy ? "Заполняю…" : "Заполнить из описания"}
      </Button>
      <p className="text-xs text-text-2">ИИ заполнит условия договора из рассказа. Имена и реквизиты — вручную или из карточки.</p>
    </section>
  );
}
