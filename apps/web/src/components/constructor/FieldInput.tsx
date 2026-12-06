"use client";

import { Input, Select, Textarea, Toggle } from "@/components/ui/Field";
import type { Field } from "@/lib/template";

type Props = { field: Field; value: unknown; error?: string; onChange: (v: unknown) => void; onBlur?: () => void };

const inputMode: Partial<Record<Field["type"], "numeric" | "decimal" | "tel" | "email">> = {
  number: "numeric", money: "decimal", inn: "numeric", ogrn: "numeric", bik: "numeric", account: "numeric", phone: "tel", email: "email",
};
const maxLen: Partial<Record<Field["type"], number>> = { inn: 12, ogrn: 15, bik: 9, account: 20 };

export function FieldInput({ field: f, value, error, onChange, onBlur }: Props) {
  const v = value === undefined || value === null ? "" : String(value);
  const common = { label: f.label, hint: f.hint, error, placeholder: f.placeholder, onBlur, name: f.id, "data-field": f.id };
  switch (f.type) {
    case "toggle":
      return <Toggle checked={value === true || value === "true"} onChange={onChange} label={f.label} hint={f.hint} />;
    case "select":
      return <Select {...common} value={v} onChange={(e) => onChange(e.target.value)} options={[...(f.required || f.default ? [] : [{ value: "", label: "Не выбрано" }]), ...(f.options ?? [])]} />;
    case "textarea":
      return <Textarea {...common} value={v} onChange={(e) => onChange(e.target.value)} maxLength={5000} />;
    case "date":
      return <Input {...common} type="date" value={v} onChange={(e) => onChange(e.target.value)} />;
    case "number":
      return (
        <Input {...common} type="text" inputMode="numeric" value={v} onChange={(e) => {
          const raw = e.target.value.replace(/[^\d]/g, "");
          onChange(raw === "" ? "" : Number(raw));
        }} />
      );
    default:
      return (
        <Input
          {...common}
          type={f.type === "email" ? "email" : "text"}
          inputMode={inputMode[f.type]}
          // Digit fields are cut after dropping non-digits (see onChange): a
          // native maxLength would cut a pasted «ИНН 7707083893» first.
          maxLength={maxLen[f.type] ? undefined : 500}
          autoComplete={f.sensitive ? "off" : undefined}
          value={v}
          onChange={(e) => {
            const raw = e.target.value;
            const max = maxLen[f.type];
            onChange(max ? raw.replace(/\D/g, "").slice(0, max) : f.type === "money" ? raw.replace(/[^\d., \u00a0\u202f]/g, "") : raw);
          }}
        />
      );
  }
}
