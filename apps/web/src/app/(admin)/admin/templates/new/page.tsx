"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button } from "@/components/ui/Button";
import { Input, Select } from "@/components/ui/Field";
import { useToast } from "@/components/ui/Toast";
import { blankBody, type TemplateRow } from "@/lib/adminTemplates";
import { api, ApiError } from "@/lib/api";
import { joinSource } from "@/lib/templateSource";

export default function NewTemplatePage() {
  return (
    <SectionGuard section="templates">
      <NewTemplate />
    </SectionGuard>
  );
}

function NewTemplate() {
  const router = useRouter();
  const toast = useToast();
  const [rows, setRows] = useState<TemplateRow[]>([]);
  const [base, setBase] = useState("");
  const [slug, setSlug] = useState("");
  const [title, setTitle] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => {
    api<{ templates: TemplateRow[] }>("/admin/templates").then((r) => setRows(r.templates)).catch(() => {});
  }, []);
  const slugOk = /^[a-z0-9-]{2,64}$/.test(slug);

  const create = async () => {
    setBusy(true);
    try {
      if (base) {
        await api(`/admin/templates/${base}/duplicate`, { method: "POST", json: { slug } });
      } else {
        const source = joinSource({ slug, title: title || "Новый документ", category: "services", description: "", keywords: [], minutes: 5, order: 100 }, blankBody);
        await api("/admin/templates", { method: "POST", json: { source } });
      }
      toast("Шаблон создан", "success");
      router.push(`/admin/templates/${slug}`);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Ошибка", "error");
      setBusy(false);
    }
  };

  return (
    <>
      <AdminPageHead title="Новый шаблон" crumb="Шаблоны" />
      <div className="flex max-w-xl flex-col gap-5 px-5 py-6 sm:px-8">
        <Select label="С чего начать" value={base} onChange={(e) => setBase(e.target.value)} options={[{ value: "", label: "С пустого шаблона" }, ...rows.map((r) => ({ value: r.slug, label: `Копия: ${r.title || r.slug}` }))]} hint="Проще всего начать с похожего документа" />
        {!base && <Input label="Название" value={title} onChange={(e) => setTitle(e.target.value)} placeholder="Договор подряда" />}
        <Input label="Адрес шаблона (slug)" value={slug} onChange={(e) => setSlug(e.target.value.trim().toLowerCase())} error={slug && !slugOk ? "Латиница в нижнем регистре, цифры и дефис" : undefined} hint="Будет в адресе страницы: /c/slug" required />
        <Button onClick={create} loading={busy} disabled={!slugOk} className="self-start">Создать и открыть редактор</Button>
      </div>
    </>
  );
}
