"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/cn";
import { adminList, statusLabel, type LawyerRequest, type LawyerStatus } from "@/lib/lawyer";
import { seesAllTopics } from "@/lib/roles";
import { categoryLabel } from "@/lib/support";

const filters: [LawyerStatus | "", string][] = [["new", "Новые"], ["answered", "Отвечены"], ["closed", "Закрытые"], ["", "Все"]];
const topics: ["lawyer" | "support" | "", string][] = [["lawyer", "Юрист"], ["support", "Сайт"], ["", "Все"]];
const tones: Record<LawyerStatus, "amber" | "green" | "gray"> = { new: "amber", answered: "green", closed: "gray" };
const when = (iso: string) => new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "short", hour: "2-digit", minute: "2-digit" });

export default function AdminLawyerPage() {
  return (
    <SectionGuard section="requests">
      <Requests />
    </SectionGuard>
  );
}

/** Requests to the lawyer, newest activity first, filtered by status. */
function Requests() {
  const toast = useToast();
  // A lawyer sees only requests to the lawyer (the server limits the list).
  const allTopics = seesAllTopics(useAuth().user?.role);
  const [status, setStatus] = useState<LawyerStatus | "">("new");
  const [topic, setTopic] = useState<"lawyer" | "support" | "">("");
  const [list, setList] = useState<LawyerRequest[] | null>(null);

  useEffect(() => {
    let cancelled = false;
    setList(null);
    adminList(status || undefined, topic || undefined)
      .then((l) => !cancelled && setList(l))
      .catch((e) => {
        if (cancelled) return;
        toast(e instanceof Error ? e.message : "Ошибка", "error");
        setList([]);
      });
    return () => {
      cancelled = true;
    };
  }, [status, topic, toast]);

  return (
    <>
      <AdminPageHead title="Обращения" crumb="Обращения" />
      <div className="flex flex-col gap-4 p-5 sm:p-8">
        {allTopics && (
          <div role="group" aria-label="Тема" className="flex flex-wrap gap-2">
            {topics.map(([v, l]) => (
              <button key={l} type="button" aria-pressed={topic === v} onClick={() => setTopic(v)} className={cn("h-9 rounded-full border border-line px-4 text-sm", topic === v ? "bg-text text-bg" : "bg-surface hover:bg-surface-2")}>
                {l}
              </button>
            ))}
          </div>
        )}
        <div role="group" aria-label="Статус" className="flex flex-wrap gap-2">
          {filters.map(([v, l]) => (
            <button key={l} type="button" aria-pressed={status === v} onClick={() => setStatus(v)} className={cn("h-9 rounded-full border border-line px-4 text-sm", status === v ? "bg-text text-bg" : "bg-surface hover:bg-surface-2")}>
              {l}
            </button>
          ))}
        </div>
        {list === null && <Skeleton className="h-24" />}
        {list?.length === 0 && <p className="text-text-2">Обращений нет.</p>}
        <ul className="flex flex-col gap-2">
          {list?.map((r) => (
            <li key={r.id}>
              <Link href={`/admin/lawyer/${r.id}`} className="flex flex-wrap items-center gap-3 rounded-2xl border border-line bg-surface p-4 hover:bg-surface-2">
                <span className="font-semibold">{r.title}</span>
                <span className="text-caption text-text-2">№{r.id.slice(0, 8)} · {when(r.updatedAt)}</span>
                <Tag tone={tones[r.status]}>{statusLabel(r)}</Tag>
                <Tag tone="gray">{r.topic === "support" ? "Сайт" : "Юрист"} · {categoryLabel(r.topic, r.category)}</Tag>
                {r.unread > 0 && <Tag tone="amber">Новых сообщений: {r.unread}</Tag>}
                {!r.complete && <Tag tone="gray">Заполнен не полностью</Tag>}
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </>
  );
}
