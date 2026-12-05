"use client";

import { useCallback, useEffect, useState } from "react";
import { Scale, Trash2 } from "lucide-react";
import { PageHead } from "@/components/account/AccountShell";
import { LawyerThread } from "@/components/lawyer/LawyerThread";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { useToast } from "@/components/ui/Toast";
import { cn } from "@/lib/cn";
import { deleteRequest, listRequests, statusLabels, type LawyerRequest, type LawyerStatus } from "@/lib/lawyer";

const tones: Record<LawyerStatus, "amber" | "green" | "gray"> = { new: "amber", answered: "green", closed: "gray" };
const date = (iso: string) => new Date(iso).toLocaleDateString("ru-RU", { day: "numeric", month: "long" });

/** «Обращения к юристу»: the user's requests and their conversations. */
export default function LawyerRequestsPage() {
  const [list, setList] = useState<LawyerRequest[] | null>(null);
  const [open, setOpen] = useState<string | null>(null);
  const [confirm, setConfirm] = useState(false);
  const toast = useToast();

  const load = useCallback(async () => {
    try {
      const l = await listRequests();
      setList(l);
      setOpen((o) => o ?? new URLSearchParams(window.location.search).get("id") ?? null);
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
      setList([]);
    }
  }, [toast]);
  useEffect(() => {
    void load();
  }, [load]);

  const remove = async () => {
    if (!open) return;
    try {
      await deleteRequest(open);
      setConfirm(false);
      setOpen(null);
      toast("Обращение удалено", "success");
      await load();
    } catch (e) {
      toast(e instanceof Error ? e.message : "Не удалось удалить", "error");
    }
  };

  return (
    <>
      <PageHead crumbs={["Кабинет", "Обращения к юристу"]} title="Обращения к юристу" />
      <div className="grid gap-6 p-5 sm:p-8 lg:grid-cols-[minmax(0,320px)_minmax(0,1fr)]">
        <section aria-label="Обращения" className="flex flex-col gap-2">
          {list === null && <Skeleton className="h-20" />}
          {list?.length === 0 && (
            <div className="flex flex-col items-start gap-2 rounded-2xl border border-line bg-surface p-5 text-text-2">
              <Scale className="size-5 text-accent" />
              <p>Обращений пока нет. Отправить документ юристу можно из конструктора: ссылка «Наш юрист» над документом.</p>
            </div>
          )}
          {list?.map((r) => (
            <button
              key={r.id}
              type="button"
              onClick={() => setOpen(r.id)}
              aria-pressed={open === r.id}
              className={cn("flex flex-col items-start gap-1 rounded-2xl border border-line bg-surface p-4 text-left transition-colors hover:bg-surface-2", open === r.id && "border-accent/50")}
            >
              <span className="font-semibold">{r.title}</span>
              <span className="text-caption text-text-2">{date(r.createdAt)}</span>
              <Tag tone={tones[r.status]}>{statusLabels[r.status]}</Tag>
            </button>
          ))}
        </section>
        <section aria-label="Переписка" className="flex min-h-[420px] flex-col gap-3 rounded-2xl border border-line bg-surface p-5">
          {open ? (
            <>
              <LawyerThread key={open} requestId={open} className="flex-1" />
              <Button variant="ghost" size="sm" className="self-start" onClick={() => setConfirm(true)}><Trash2 className="size-4" />Удалить обращение</Button>
            </>
          ) : (
            <p className="text-text-2">{list?.length ? "Выберите обращение слева." : ""}</p>
          )}
        </section>
      </div>
      <Modal open={confirm} onClose={() => setConfirm(false)} title="Удалить обращение?" footer={<><Button variant="ghost" onClick={() => setConfirm(false)}>Отмена</Button><Button variant="danger" onClick={remove}>Удалить</Button></>}>
        <p className="text-text-2">Удалить обращение и переписку? Юрист их больше не увидит.</p>
      </Modal>
    </>
  );
}
