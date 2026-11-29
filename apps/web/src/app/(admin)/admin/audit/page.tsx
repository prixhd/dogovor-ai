"use client";

import { useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Skeleton } from "@/components/ui/Card";
import { Table, Td, Th } from "@/components/ui/Table";
import { api } from "@/lib/api";
import { formatDate, formatRate } from "@/lib/calc";
import { roleLabels, type Role } from "@/lib/roles";

type Entry = { id: string; actorEmail: string; action: string; target: string; details: Record<string, string>; createdAt: string };

const actions: Record<string, string> = {
  "user.role": "Смена роли",
  "user.block": "Блокировка",
  "user.unblock": "Разблокировка",
  "user.role.cli": "Роль через консоль",
  "key_rate.set": "Ключевая ставка",
  "key_rate.delete": "Удаление ставки",
  "article.create": "Новая статья",
  "article.save": "Статья сохранена",
  "article.publish": "Статья опубликована",
  "article.unpublish": "Статья снята",
  "article.delete": "Статья удалена",
  upload: "Загрузка картинки",
};
const fmt = new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "short", hour: "2-digit", minute: "2-digit" });
const role = (r?: string) => (r && r in roleLabels ? roleLabels[r as Role] : r ?? "");

function describe(e: Entry): string {
  if (e.action === "user.role") return `${role(e.details.from)} → ${role(e.details.to)}`;
  if (e.action === "user.role.cli") return `→ ${role(e.details.to)}`;
  if (e.action === "key_rate.set") return `${e.details.previous ? `${formatRate(e.details.previous)} → ` : ""}${formatRate(e.details.rate)} с ${formatDate(e.target)}`;
  if (e.action === "key_rate.delete") return `${e.details.rate ? formatRate(e.details.rate) : ""} с ${formatDate(e.target)}`;
  return "";
}

export default function AdminAuditPage() {
  return (
    <SectionGuard section="audit">
      <Audit />
    </SectionGuard>
  );
}

function Audit() {
  const [entries, setEntries] = useState<Entry[] | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    api<{ entries: Entry[] }>("/admin/audit").then((r) => setEntries(r.entries)).catch((e) => setError(e instanceof Error ? e.message : "Ошибка"));
  }, []);
  return (
    <>
      <AdminPageHead title="Журнал действий" crumb="Журнал" />
      <div className="px-5 py-6 sm:px-8">
        {error && <p role="alert" className="mb-4 rounded-xl bg-[#fde3df] px-4 py-3 text-sm text-[#b8392f]">{error}</p>}
        {!entries ? (
          <Skeleton className="h-72 rounded-2xl" />
        ) : entries.length === 0 ? (
          <p className="rounded-2xl border border-dashed border-line py-16 text-center text-text-2">Действий пока не было</p>
        ) : (
          <Table>
            <thead><tr><Th>Когда</Th><Th>Кто</Th><Th>Действие</Th><Th className="hidden md:table-cell">Изменение</Th><Th className="hidden lg:table-cell">Пользователь (id)</Th></tr></thead>
            <tbody>
              {entries.map((e) => (
                <tr key={e.id}>
                  <Td className="whitespace-nowrap text-text-2">{fmt.format(new Date(e.createdAt))}</Td>
                  <Td className="max-w-[200px] truncate">{e.actorEmail || "консоль"}</Td>
                  <Td className="font-medium">{actions[e.action] ?? e.action}</Td>
                  <Td className="hidden md:table-cell">{describe(e)}</Td>
                  <Td className="hidden font-mono text-xs text-text-2 lg:table-cell">{e.target}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </div>
    </>
  );
}
