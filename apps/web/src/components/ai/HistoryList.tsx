"use client";

import Link from "next/link";
import { FileSearch, FileText, History, MessageSquare, Trash2 } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { useToast } from "@/components/ui/Toast";
import { api } from "@/lib/api";
import { useListPage } from "@/lib/useListPage";
import { ListPagination } from "@/components/ui/ListPagination";
import type { Conversation } from "@/lib/aiSection";
import { useAuth } from "@/lib/auth";

const fmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

/** «История»: saved dialogs and drafted documents of the signed-in user. */
export function HistoryList({ active, onOpenChat }: { active: boolean; onOpenChat: (id: string) => void }) {
  const { user, loading } = useAuth();
  const toast = useToast();
  const { items: list, error, page, pages, setPage, refresh } =
    useListPage<Conversation, "conversations">("/ai/conversations", "conversations", user?.id ?? null, active);

  if (loading) return null;
  if (!user) {
    return (
      <div className="flex flex-col items-start gap-4 rounded-3xl border border-line bg-surface p-6 shadow-soft">
        <span className="grid size-11 place-items-center rounded-2xl bg-surface-2"><History className="size-5" /></span>
        <h2 className="font-display text-xl font-bold">История доступна после входа</h2>
        <p className="text-text-2">После входа можно вернуться к сохранённым диалогам и документам.</p>
        <LinkButton href={`/login?next=${encodeURIComponent("/ai?tab=history")}`}>Войти</LinkButton>
      </div>
    );
  }

  const remove = async (c: Conversation) => {
    try {
      await api(`/ai/conversations/${c.id}`, { method: "DELETE" });
      refresh();
      toast("Удалено из истории", "success");
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  };

  return (
    <div className="flex flex-col gap-4">
      <Link href="/account/settings#privacy" className="self-start text-sm text-accent-text hover:underline">Настроить хранение истории</Link>
      {error ? (
        <p role="alert" className="text-sm text-danger">{error} <button onClick={() => refresh()} className="underline">Повторить</button></p>
      ) : !list ? (
        <p className="text-sm text-text-2">Загружаю историю…</p>
      ) : list.length === 0 ? (
        <div className="rounded-3xl border border-dashed border-line bg-surface px-6 py-12">
          <h2 className="font-display text-lg font-bold">История пуста</h2>
          <p className="mt-1 text-text-2">Здесь появятся диалоги, если сохранение истории включено.</p>
        </div>
      ) : (
        <ul className="flex flex-col gap-2" aria-label="История">
          {list.map((c) => {
            const Icon = c.kind === "draft" ? FileText : c.kind === "check" ? FileSearch : MessageSquare;
            const docLink = c.documentId ? (c.kind === "check" ? `/check/${c.documentId}` : `/d/${c.documentId}`) : null;
            const kindLabel = {
              chat: "Подбор документа",
              draft: c.documentId ? "Составленный документ" : "Документ удалён",
              check: c.documentId ? "Проверка договора" : "Проверка удалена",
            }[c.kind];
            const body = (
              <>
                <span className="grid size-10 shrink-0 place-items-center rounded-xl bg-ai-soft text-ai-strong"><Icon className="size-5" /></span>
                <span className="flex min-w-0 flex-1 flex-col">
                  <span className="truncate font-semibold">{c.title}</span>
                  <span className="text-xs text-text-2">
                    {kindLabel}, {fmt.format(new Date(c.updatedAt))}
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
      )}
      <ListPagination page={page} pages={pages} label="Страницы истории ИИ" onChange={setPage} />
    </div>
  );
}
