"use client";

import { useRef } from "react";
import { Bold, Heading2, Heading3, ImagePlus, Link2, List, ListOrdered, Quote } from "lucide-react";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { wrapSelection, type FormatKind } from "@/lib/articles";

const actions: [Exclude<FormatKind, "image">, string, typeof Bold][] = [
  ["h2", "Заголовок раздела", Heading2],
  ["h3", "Подзаголовок", Heading3],
  ["bold", "Жирный", Bold],
  ["ul", "Список", List],
  ["ol", "Нумерованный список", ListOrdered],
  ["quote", "Цитата", Quote],
  ["link", "Ссылка", Link2],
];

/** Upload an image and return its URL (shared by the toolbar and the cover). */
export async function uploadImage(file: File): Promise<string> {
  const form = new FormData();
  form.append("file", file);
  return (await api<{ url: string }>("/admin/uploads", { method: "POST", body: form })).url;
}

/** Formatting buttons for a Markdown textarea. */
export function MarkdownToolbar({ target, value, onChange }: { target: React.RefObject<HTMLTextAreaElement | null>; value: string; onChange: (v: string) => void }) {
  const file = useRef<HTMLInputElement>(null);
  const toast = useToast();
  const apply = (kind: FormatKind, url?: string) => {
    // Read the live text from the field: an image is inserted after an async
    // upload, when the `value` captured at click time may already be stale.
    const el = target.current;
    const current = el?.value ?? value;
    const start = el?.selectionStart ?? current.length;
    const end = el?.selectionEnd ?? current.length;
    const r = wrapSelection(current, start, end, kind, url);
    onChange(r.text);
    requestAnimationFrame(() => {
      el?.focus();
      el?.setSelectionRange(r.start, r.end);
    });
  };
  const upload = async (f: File | undefined) => {
    if (!f) return;
    try {
      apply("image", await uploadImage(f));
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось загрузить картинку", "error");
    } finally {
      if (file.current) file.current.value = "";
    }
  };
  return (
    <div role="toolbar" aria-label="Форматирование" className="flex flex-wrap gap-1 rounded-xl border border-line bg-surface-2/50 p-1">
      {actions.map(([k, label, Icon]) => (
        <button key={k} type="button" onClick={() => apply(k)} aria-label={label} title={label} className="grid size-9 place-items-center rounded-lg text-text-2 hover:bg-surface hover:text-text">
          <Icon className="size-4" />
        </button>
      ))}
      <button type="button" onClick={() => file.current?.click()} aria-label="Картинка" title="Картинка" className="grid size-9 place-items-center rounded-lg text-text-2 hover:bg-surface hover:text-text">
        <ImagePlus className="size-4" />
      </button>
      <input ref={file} type="file" accept="image/png,image/jpeg,image/webp,image/gif" className="sr-only" aria-label="Загрузить картинку в текст" onChange={(e) => upload(e.target.files?.[0])} />
    </div>
  );
}
