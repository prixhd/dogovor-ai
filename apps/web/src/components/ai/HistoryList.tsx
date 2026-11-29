"use client";

import Link from "next/link";
import { useCallback, useEffect, useRef, useState } from "react";
import { FileSearch, FileText, History, MessageSquare, Trash2 } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { useToast } from "@/components/ui/Toast";
import { api } from "@/lib/api";
import type { Conversation } from "@/lib/aiSection";
import { useAuth } from "@/lib/auth";

const fmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** «История»: saved dialogs and drafted documents of the signed-in user. */
export function HistoryList({ active, onOpenChat }: { active: boolean; onOpenChat: (id: string) => void }) {
  const { user, loading } = useAuth();
  const toast = useToast();
  const [list, setList] = useState<Conversation[] | null>(null);
  const [error, setError] = useState("");
  // A list request started before a deletion must not bring the deleted item back.
  const seq = useRef(0);

  const load = useCallback(async () => {
    const mine = ++seq.current;
    try {
      const r = await api<{ conversations: Conversation[] }>("/ai/conversations");
      if (mine !== seq.current) return;
      setList(r.conversations);
      setError("");
    } catch (e) {
      if (mine === seq.current) setError(e instanceof Error ? e.message : "Ошибка загрузки");
    }
  }, []);
  useEffect(() => {
    if (active && user) load();
  }, [active, user, load]);

  if (loading) return null;
  if (!user) {
    return (
      <div className="flex flex-col items-start gap-4 rounded-3xl border border-line bg-surface p-6 shadow-soft">
        <span className="grid size-11 place-items-center rounded-2xl bg-surface-2"><History className="size-5" /></span>
        <h2 className="font-display text-xl font-bold">История доступна после входа</h2>
        <p className="text-text-2">Вопросы и составленные документы сохраняются в вашем профиле, к ним можно вернуться и продолжить.</p>
        <LinkButton href={`/login?next=${encodeURIComponent("/ai?tab=history")}`}>Войти</LinkButton>
      </div>
    );
  }

  const remove = async (c: Conversation) => {
    seq.current++;
    try {
      await api(`/ai/conversations/${c.id}`, { method: "DELETE" });
      seq.current++; // a list load that started during the DELETE is stale too
      setList((xs) => (xs ?? []).filter((x) => x.id !== c.id));
      toast("Удалено из истории", "success");
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  };

  if (error) return <p role="alert" className="text-sm text-danger">{error} <button onClick={load} className="underline">Повторить</button></p>;
  if (!list) return <p className="text-sm text-text-2">Загружаю историю…</p>;
  if (list.length === 0) {
    return (
      <div className="rounded-3xl border border-dashed border-line bg-surface px-6 py-12">
        <h2 className="font-display text-lg font-bold">История пуста</h2>
        <p className="mt-1 text-text-2">Здесь появятся ваши вопросы и составленные документы.</p>
      </div>
    );
  }
  return (
    <ul className="flex flex-col gap-2" aria-label="История">
      {list.map((c) => {
        const Icon = c.kind === "draft" ? FileText : c.kind === "check" ? FileSearch : MessageSquare;
        const docLink = c.documentId ? (c.kind === "check" ? `/check/${c.documentId}` : `/d/${c.documentId}`) : null;
        const kindLabel = {
          chat: "Вопрос по нормам",
          draft: c.documentId ? "Составленный документ" : "Документ удалён",
          check: c.documentId ? "Проверка договора" : "Проверка удалена",
        }[c.kind];
        const body = (
          <>
            <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-ai-soft text-ai-strong"><Icon className="size-5" /></span>
            <span className="flex min-w-0 flex-1 flex-col">
              <span className="truncate font-semibold">{c.title}</span>
              <span className="text-xs text-text-2">
                {kindLabel} · {fmt.format(new Date(c.updatedAt))}
              </span>
            </span>
          </>
        );
        const cls = "flex min-w-0 flex-1 items-center gap-3 rounded-2xl p-3 text-left transition-colors hover:bg-surface-2";
        return (
          <li key={c.id} className="flex items-center gap-1 rounded-2xl border border-line bg-surface pr-2">
            {c.kind === "chat" ? (
              <button onClick={() => onOpenChat(c.id)} className={cls}>{body}</button>
            ) : docLink ? (
              <Link href={docLink} className={cls}>{body}</Link>
            ) : (
              <div className={cls}>{body}</div>
            )}
            <button onClick={() => remove(c)} aria-label={`Удалить «${c.title}»`} className="grid size-9 shrink-0 place-items-center rounded-full text-text-2 hover:bg-surface-2 hover:text-danger"><Trash2 className="size-4" /></button>
          </li>
        );
      })}
    </ul>
  );
}
