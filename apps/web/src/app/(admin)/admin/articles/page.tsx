"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { Plus } from "lucide-react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { slugify } from "@/lib/articles";

type Row = { id: string; slug: string; title: string; status: "draft" | "published"; publishedAt?: string; updatedAt: string };
const fmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short", year: "numeric" });

export default function AdminArticlesPage() {
  return (
    <SectionGuard section="articles">
      <Articles />
    </SectionGuard>
  );
}

function Articles() {
  const router = useRouter();
  const toast = useToast();
  const [rows, setRows] = useState<Row[] | null>(null);
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState("");
  const [slug, setSlug] = useState("");
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    api<{ articles: Row[] }>("/admin/articles").then((r) => setRows(r.articles)).catch(() => setRows([]));
  }, []);

  const create = async () => {
    setBusy(true);
    try {
      const r = await api<{ article: { id: string } }>("/admin/articles", { method: "POST", json: { title, slug: slug || slugify(title) } });
      router.push(`/admin/articles/${r.article.id}`);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось создать", "error");
      setBusy(false);
    }
  };

  return (
    <>
      <AdminPageHead title="Статьи" crumb="Статьи" actions={<Button size="sm" onClick={() => setOpen(true)}><Plus className="size-4" />Создать</Button>} />
      <div className="p-5 sm:p-8">
        {!rows ? (
          <Skeleton className="h-64" />
        ) : rows.length === 0 ? (
          <p className="text-text-2">Статей пока нет.</p>
        ) : (
          <Table aria-label="Статьи">
            <thead>
              <tr><Th>Заголовок</Th><Th>Статус</Th><Th className="hidden md:table-cell">Опубликована</Th><Th className="hidden md:table-cell">Изменена</Th></tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.id}>
                  <Td><Link href={`/admin/articles/${r.id}`} className="font-medium hover:text-accent-text">{r.title}</Link><span className="block text-xs text-text-2">/articles/{r.slug}</span></Td>
                  <Td><Tag tone={r.status === "published" ? "green" : "gray"}>{r.status === "published" ? "Опубликована" : "Черновик"}</Tag></Td>
                  <Td className="hidden text-sm text-text-2 md:table-cell">{r.publishedAt ? fmt.format(new Date(r.publishedAt)) : "—"}</Td>
                  <Td className="hidden text-sm text-text-2 md:table-cell">{fmt.format(new Date(r.updatedAt))}</Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </div>
      <Modal
        open={open}
        onClose={() => setOpen(false)}
        title="Новая статья"
        footer={<><Button variant="ghost" onClick={() => setOpen(false)}>Отмена</Button><Button onClick={create} loading={busy} disabled={!title.trim()}>Создать</Button></>}
      >
        <div className="flex flex-col gap-3">
          <label className="flex flex-col gap-1.5 text-sm font-medium">Заголовок<input autoFocus value={title} onChange={(e) => setTitle(e.target.value)} maxLength={200} className="h-11 rounded-xl border border-line-strong bg-bg px-3 font-normal outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" /></label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">Адрес страницы<input value={slug} placeholder={slugify(title) || "kak-sostavit-dogovor"} onChange={(e) => setSlug(e.target.value.toLowerCase())} className="h-11 rounded-xl border border-line-strong bg-bg px-3 font-mono text-sm font-normal outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" /></label>
        </div>
      </Modal>
    </>
  );
}
