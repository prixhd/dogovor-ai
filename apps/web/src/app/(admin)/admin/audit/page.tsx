"use client";

import { useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/Card";
import { Table, Td, Th } from "@/components/ui/Table";
import { api } from "@/lib/api";
import { actionLabel, describeEntry, entryObject } from "@/lib/audit";

type Entry = { id: string; actorEmail: string; action: string; target: string; targetEmail: string; details: Record<string, unknown>; createdAt: string };

/** Entries per page (the API page size). */
const PAGE = 50;

const fmt = new Intl.DateTimeFormat("ru-RU", { day: "2-digit", month: "short", year: "numeric", hour: "2-digit", minute: "2-digit" });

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
  const [page, setPage] = useState(1);
  useEffect(() => {
    setEntries(null);
    api<{ entries: Entry[] }>(`/admin/audit?page=${page}`).then((r) => setEntries(r.entries)).catch((e) => setError(e instanceof Error ? e.message : "Ошибка"));
  }, [page]);
  return (
    <>
      <AdminPageHead title="Журнал действий" crumb="Журнал" />
      <div className="px-5 py-6 sm:px-8">
        {error && <p role="alert" className="mb-4 rounded-xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">{error}</p>}
        {!entries ? (
          <Skeleton className="h-72 rounded-2xl" />
        ) : entries.length === 0 && page === 1 ? (
          <p className="rounded-2xl border border-dashed border-line py-16 text-center text-text-2">Действий пока не было</p>
        ) : (
          <Table>
            <thead><tr><Th>Когда</Th><Th>Кто</Th><Th>Действие</Th><Th className="hidden sm:table-cell">Объект</Th><Th className="hidden md:table-cell">Изменение</Th></tr></thead>
            <tbody>
              {entries.map((e) => (
                <tr key={e.id}>
                  <Td className="whitespace-nowrap text-text-2">{fmt.format(new Date(e.createdAt))}</Td>
                  <Td className="max-w-[200px] truncate">{e.actorEmail || "консоль"}</Td>
                  <Td className="font-medium">{actionLabel(e.action)}</Td>
                  <Td className="hidden max-w-[220px] truncate sm:table-cell" title={e.target}>{entryObject(e)}</Td>
                  <Td className="hidden md:table-cell">{describeEntry(e)}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
        {entries && (page > 1 || entries.length === PAGE) && (
          <div className="mt-4 flex items-center justify-end gap-3 text-sm text-text-2">
            <Button size="sm" variant="secondary" disabled={page <= 1} onClick={() => setPage(page - 1)}>Новее</Button>
            <span>Страница {page}</span>
            <Button size="sm" variant="secondary" disabled={entries.length < PAGE} onClick={() => setPage(page + 1)}>Старее</Button>
          </div>
        )}
      </div>
    </>
  );
}
