"use client";

import { useState } from "react";
import { ChevronDown } from "lucide-react";
import { DocSheet } from "@/components/constructor/DocSheet";
import { FieldInput } from "@/components/constructor/FieldInput";
import { cn } from "@/lib/cn";
import { evalCond, type Data, type RenderedDoc, type Template } from "@/lib/template";

type Props = { doc?: RenderedDoc; template?: Template; data: Data; setData: (d: Data) => void };

/** Live preview with editable test data. */
export function PreviewPane({ doc, template, data, setData }: Props) {
  const [open, setOpen] = useState(false);
  const fields = template?.steps.flatMap((s) => s.fields).filter((f) => evalCond(f.showIf, data)) ?? [];
  return (
    <div className="flex min-w-0 flex-col gap-3">
      <div className="rounded-2xl border border-line">
        <button type="button" onClick={() => setOpen(!open)} aria-expanded={open} className="flex w-full items-center justify-between px-4 py-3 text-sm font-medium">
          Тестовые данные для предпросмотра <span className="text-text-2">({fields.length} полей)</span>
          <ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} />
        </button>
        {open && (
          <div className="grid max-h-[420px] gap-3 overflow-y-auto border-t border-line p-4 sm:grid-cols-2">
            {fields.map((f) => (
              <FieldInput key={f.id} field={f} value={data[f.id]} onChange={(v) => setData({ ...data, [f.id]: v })} />
            ))}
          </div>
        )}
      </div>
      <div className="rounded-3xl bg-surface-2/60 p-3" data-testid="template-preview">
        <DocSheet doc={doc ?? null} />
      </div>
    </div>
  );
}
