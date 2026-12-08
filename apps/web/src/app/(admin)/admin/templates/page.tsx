"use client";

import Link from "next/link";
import { useCallback, useEffect, useState } from "react";
import { Copy, EyeOff, Plus, Search } from "lucide-react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button, LinkButton } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Input } from "@/components/ui/Field";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { statusLabels, type TemplateRow } from "@/lib/adminTemplates";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { useRouter } from "next/navigation";

export default function AdminTemplatesPage() {
  return (
    <SectionGuard section="templates">
      <TemplatesList />
    </SectionGuard>
  );
}

function TemplatesList() {
  const { user } = useAuth();
  const toast = useToast();
  const router = useRouter();
  const [rows, setRows] = useState<TemplateRow[] | null>(null);
  const [q, setQ] = useState("");
  const [dup, setDup] = useState<TemplateRow | null>(null);
  const [newSlug, setNewSlug] = useState("");
  const [unpub, setUnpub] = useState<TemplateRow | null>(null);

  const load = useCallback(async () => {
    try {
      setRows((await api<{ templates: TemplateRow[] }>("/admin/templates")).templates);
    } catch (e) {
      toast(e instanceof Error ? e.message : "Ошибка", "error");
    }
  }, [toast]);
  useEffect(() => {
    load();
  }, [load]);

  const duplicate = async () => {
    if (!dup) return;
    try {
      await api(`/admin/templates/${dup.slug}/duplicate`, { method: "POST", json: { slug: newSlug } });
      toast("Копия создана", "success");
      router.push(`/admin/templates/${newSlug}`);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Ошибка", "error");
    }
  };
  const unpublish = async () => {
    if (!unpub) return;
    try {
      await api(`/admin/templates/${unpub.slug}/unpublish`, { method: "POST" });
      toast("Шаблон снят с публикации", "success");
      setUnpub(null);
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Ошибка", "error");
    }
  };

  const list = (rows ?? []).filter((r) => !q || `${r.slug} ${r.title}`.toLowerCase().includes(q.toLowerCase()));
  const slugOk = /^[a-z0-9-]{2,64}$/.test(newSlug);
  return (
    <>
      <AdminPageHead title="Шаблоны" crumb="Шаблоны" actions={<LinkButton href="/admin/templates/new" size="sm"><Plus className="size-4" />Создать</LinkButton>} />
      <div className="flex flex-col gap-4 px-5 py-6 sm:px-8">
        <div className="flex h-11 max-w-md items-center gap-2 rounded-xl border border-line px-3 focus-within:border-ai">
          <Search className="size-4 text-text-2" />
          <input aria-label="Поиск шаблона" value={q} onChange={(e) => setQ(e.target.value)} placeholder="Название или slug…" className="flex-1 bg-transparent text-sm outline-none" />
        </div>
        {!rows ? (
          <Skeleton className="h-72 rounded-2xl" />
        ) : list.length === 0 ? (
          <p className="rounded-2xl border border-dashed border-line py-16 text-center text-text-2">Шаблонов не нашлось</p>
        ) : (
          <Table>
            <thead><tr><Th>Название</Th><Th className="hidden md:table-cell">slug</Th><Th>На сайте</Th><Th>Последняя версия</Th><Th className="w-40"><span className="sr-only">Действия</span></Th></tr></thead>
            <tbody>
              {list.map((r) => (
                <tr key={r.slug} className="hover:bg-surface-2/40">
                  <Td><Link href={`/admin/templates/${r.slug}`} className="font-medium hover:text-accent-text">{r.title || r.slug}</Link></Td>
                  <Td className="hidden font-mono text-xs text-text-2 md:table-cell">{r.slug}</Td>
                  <Td className="whitespace-nowrap">{r.publishedVersion ? `версия ${r.publishedVersion}` : <span className="text-text-2">не опубликован</span>}</Td>
                  <Td className="whitespace-nowrap">{r.latestVersion} <Tag tone={statusLabels[r.latestStatus].tone}>{statusLabels[r.latestStatus].label}</Tag></Td>
                  <Td>
                    <div className="flex justify-end gap-1">
                      <Button size="sm" variant="ghost" onClick={() => { setDup(r); setNewSlug(`${r.slug}-copy`); }} aria-label={`Дублировать ${r.slug}`}><Copy className="size-4" /><span className="hidden lg:inline">Дублировать</span></Button>
                      {user?.role === "admin" && r.publishedVersion && <Button size="sm" variant="ghost" onClick={() => setUnpub(r)} aria-label={`Снять ${r.slug} с публикации`}><EyeOff className="size-4" /></Button>}
                    </div>
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </div>
      <Modal open={!!dup} onClose={() => setDup(null)} title={`Копия шаблона «${dup?.title ?? ""}»`} footer={<><Button variant="ghost" onClick={() => setDup(null)}>Отмена</Button><Button onClick={duplicate} disabled={!slugOk}>Создать копию</Button></>}>
        <Input label="Адрес нового шаблона (slug)" value={newSlug} onChange={(e) => setNewSlug(e.target.value.trim().toLowerCase())} error={newSlug && !slugOk ? "Латиница в нижнем регистре, цифры и дефис" : undefined} hint="Например: arenda-kvartiry-posutochno" />
      </Modal>
      <Modal open={!!unpub} onClose={() => setUnpub(null)} title="Снять шаблон с публикации?" footer={<><Button variant="ghost" onClick={() => setUnpub(null)}>Отмена</Button><Button variant="danger" onClick={unpublish}>Снять</Button></>}>
        <p className="text-text-2">«{unpub?.title}» пропадёт из каталога. Уже составленные документы будут открываться.</p>
      </Modal>
    </>
  );
}
