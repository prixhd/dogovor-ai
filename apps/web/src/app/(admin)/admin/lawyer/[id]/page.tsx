"use client";

import { use, useCallback, useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { DocSheet } from "@/components/constructor/DocSheet";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { cn } from "@/lib/cn";
import { adminGet, adminReply, adminSetStatus, replyLabel, statusLabel, type LawyerMessage, type LawyerRequest } from "@/lib/lawyer";
import { categoryLabel } from "@/lib/support";
import type { RenderedDoc } from "@/lib/template";

const when = (iso: string) => new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export default function AdminLawyerRequestPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return (
    <SectionGuard section="requests">
      <RequestCard id={id} />
    </SectionGuard>
  );
}

/** One request: the document as sent on the left, the conversation on the right. */
function RequestCard({ id }: { id: string }) {
  const toast = useToast();
  const [req, setReq] = useState<LawyerRequest | null>(null);
  const [msgs, setMsgs] = useState<LawyerMessage[]>([]);
  const [doc, setDoc] = useState<RenderedDoc | null>(null);
  const [error, setError] = useState("");
  const [text, setText] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const r = await adminGet(id);
      setReq(r.request);
      setMsgs(r.messages);
      setDoc(r.document);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Обращение не найдено");
    }
  }, [id]);
  useEffect(() => {
    void load();
  }, [load]);

  const reply = async () => {
    if (!text.trim()) return;
    setBusy(true);
    try {
      await adminReply(id, text);
      setText("");
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Не удалось отправить", "error");
    } finally {
      setBusy(false);
    }
  };

  const setStatus = async (s: "closed" | "new") => {
    try {
      await adminSetStatus(id, s);
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  };

  if (error) return <p className="p-8 text-text-2">{error}</p>;
  if (!req) return <Skeleton className="m-8 h-96" />;

  return (
    <>
      <AdminPageHead title={req.title} crumb="Обращения" />
      <div className="grid gap-6 p-5 sm:p-8 xl:grid-cols-[minmax(0,1fr)_minmax(0,420px)]">
        <section aria-label="Документ" className="flex min-w-0 flex-col gap-3">
          {!req.complete && <p className="rounded-2xl bg-tag-amber px-4 py-2 text-caption text-tag-amber-fg">Отправлено с незаполненными полями</p>}
          {req.guestEmail && <p className="rounded-2xl border border-line bg-surface px-4 py-3 text-sm">Почта для ответа: {req.guestEmail}</p>}
          {doc ? (
            <DocSheet doc={doc} />
          ) : !req.templateSlug ? (
            <p className="text-text-2">Документ не прикреплён.</p>
          ) : (
            <p className="text-text-2">Версия шаблона больше недоступна: документ не отрисовать.</p>
          )}
        </section>
        <section aria-label="Переписка" className="flex flex-col gap-3 self-start rounded-2xl border border-line bg-surface p-5">
          <div className="flex flex-wrap items-center gap-2">
            <Tag tone={req.status === "new" ? "amber" : req.status === "answered" ? "green" : "gray"}>{statusLabel(req)}</Tag>
            <Tag tone="gray">{req.topic === "support" ? "Сайт" : "Юрист"} · {categoryLabel(req.topic, req.category)}</Tag>
            <span className="text-caption text-text-2">№{req.id.slice(0, 8)}</span>
          </div>
          <div data-testid="admin-thread" className="flex max-h-[50vh] flex-col gap-2 overflow-y-auto">
            {msgs.length === 0 && <p className="text-caption text-text-2">Человек отправил документ без вопроса.</p>}
            {msgs.map((m) => (
              <div key={m.id} className={cn("max-w-[90%] whitespace-pre-wrap rounded-2xl px-3 py-2 text-sm", m.author === "staff" ? "self-end bg-accent/10" : "self-start bg-surface-2")}>
                {m.text}
                <span className="mt-1 block text-[11px] text-text-2">{m.author === "staff" ? (req.topic === "support" ? "Поддержка" : "Юрист") : "Пользователь"} · {when(m.createdAt)}</span>
              </div>
            ))}
          </div>
          <label className="flex flex-col gap-1.5 text-sm">
            {replyLabel(req.topic)}
            <textarea value={text} onChange={(e) => setText(e.target.value.slice(0, 2000))} rows={4} className="resize-y rounded-xl border border-line bg-bg px-3 py-2 outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10" />
          </label>
          <p className="text-caption text-text-2">{req.guestEmail ? "Ответ придёт гостю на почту целиком." : `Человеку придёт письмо «${req.topic === "support" ? "Ответ на ваше обращение" : "Юрист ответил"}» со ссылкой, без текста ответа.`}</p>
          <div className="flex flex-wrap gap-2">
            <Button onClick={reply} loading={busy} disabled={!text.trim()}>Ответить</Button>
            {req.status !== "closed" ? (
              <Button variant="secondary" onClick={() => setStatus("closed")}>Закрыть обращение</Button>
            ) : (
              <Button variant="secondary" onClick={() => setStatus("new")}>Вернуть в новые</Button>
            )}
          </div>
        </section>
      </div>
    </>
  );
}
