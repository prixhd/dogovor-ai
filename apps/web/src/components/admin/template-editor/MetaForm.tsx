"use client";

import { Input, Select, Textarea } from "@/components/ui/Field";
import { categories } from "@/lib/catalog";
import type { TemplateMeta } from "@/lib/templateSource";

type Props = { meta: TemplateMeta; onChange: (m: TemplateMeta) => void; readOnly?: boolean };

export function MetaForm({ meta, onChange, readOnly }: Props) {
  const set = <K extends keyof TemplateMeta>(k: K, v: TemplateMeta[K]) => onChange({ ...meta, [k]: v });
  return (
    <fieldset disabled={readOnly} className="grid gap-4 sm:grid-cols-2">
      <Input label="Название" value={meta.title} onChange={(e) => set("title", e.target.value)} className="sm:col-span-2" required />
      <Select label="Категория" value={meta.category} onChange={(e) => set("category", e.target.value)} options={Object.entries(categories).map(([value, c]) => ({ value, label: c.label }))} />
      <Input label="Минут на заполнение" type="number" min={1} max={60} value={meta.minutes || ""} onChange={(e) => set("minutes", Number(e.target.value) || 0)} />
      <Textarea label="Описание для каталога" value={meta.description} onChange={(e) => set("description", e.target.value)} className="sm:col-span-2" />
      <Input
        label="Ключевые слова для поиска"
        hint="Через запятую: аренда, квартира, наём"
        value={meta.keywords.join(", ")}
        onChange={(e) => set("keywords", e.target.value.split(",").map((s) => s.trim()).filter(Boolean))}
        className="sm:col-span-2"
      />
      <Input label="Адрес шаблона (slug)" value={meta.slug} disabled hint="Меняется только через «Дублировать»" className="sm:col-span-2" />
    </fieldset>
  );
}
