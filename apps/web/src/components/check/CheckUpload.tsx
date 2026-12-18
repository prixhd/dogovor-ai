"use client";

import { useRouter } from "next/navigation";
import { useRef, useState } from "react";
import { FileSearch, FileText, Upload, X } from "lucide-react";
import { Button, LinkButton } from "@/components/ui/Button";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { checkFileError } from "@/lib/check";
import { cn } from "@/lib/cn";

const mb = new Intl.NumberFormat("ru-RU", { maximumFractionDigits: 1 });
const kb = (n: number) => (n < 1024 * 1024 ? `${Math.max(1, Math.round(n / 1024))}\u00a0КБ` : `${mb.format(n / 1024 / 1024)}\u00a0МБ`);

/** Upload a contract for an AI check (signed-in users). */
export function CheckUpload() {
  const { user, loading } = useAuth();
  const router = useRouter();
  const input = useRef<HTMLInputElement>(null);
  const [file, setFile] = useState<File | null>(null);
  const [drag, setDrag] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  if (loading) return null;
  if (!user) {
    return (
      <div className="flex flex-col items-start gap-4 rounded-3xl border border-line bg-surface p-6 shadow-soft" data-testid="check-login">
        <span className="grid size-11 place-items-center rounded-2xl bg-surface-2"><FileSearch className="size-5" /></span>
        <h2 className="font-display text-xl font-bold">Проверка доступна после входа</h2>
        <p className="text-text-2">Результат сохранится в кабинете и в истории ИИ-помощника: к нему можно вернуться, принять правки и скачать договор.</p>
        <div className="flex flex-wrap gap-2">
          <LinkButton href={`/login?next=${encodeURIComponent("/check")}`}>Войти</LinkButton>
          <LinkButton href={`/register?next=${encodeURIComponent("/check")}`} variant="secondary">Создать аккаунт</LinkButton>
        </div>
      </div>
    );
  }

  const pick = (f: File | undefined) => {
    if (!f) return;
    const err = checkFileError(f);
    setError(err ?? "");
    setFile(err ? null : f);
  };
  const submit = async () => {
    if (!file || busy) return;
    setBusy(true);
    setError("");
    try {
      const form = new FormData();
      form.append("file", file);
      const r = await api<{ document: { id: string } }>("/checks", { method: "POST", body: form });
      router.push(`/check/${r.document.id}`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось проверить договор. Попробуйте ещё раз");
      setBusy(false);
    }
  };

  return (
    <div className="flex flex-col gap-4 rounded-3xl border border-line bg-surface p-5 shadow-soft sm:p-6">
      <label
        htmlFor="check-file"
        onDragOver={(e) => {
          e.preventDefault();
          setDrag(true);
        }}
        onDragLeave={() => setDrag(false)}
        onDrop={(e) => {
          e.preventDefault();
          setDrag(false);
          pick(e.dataTransfer.files[0]);
        }}
        className={cn(
          "flex cursor-pointer flex-col items-center justify-center gap-2 rounded-2xl border-2 border-dashed px-4 py-10 text-center transition-colors",
          "focus-within:border-ai focus-within:ring-4 focus-within:ring-ai/20",
          drag ? "border-ai bg-ai-soft" : "border-line hover:border-ai/60 hover:bg-ai-soft/40",
        )}
      >
        <Upload className="size-7 text-text-2" aria-hidden />
        <span className="font-semibold">Перетащите договор или выберите файл</span>
        <span className="text-caption text-text-2">DOCX, PDF с текстом на каждой странице или TXT. До 10 МБ и 50 000 знаков</span>
        <input id="check-file" ref={input} type="file" accept=".docx,.pdf,.txt" className="sr-only" onChange={(e) => pick(e.target.files?.[0])} />
      </label>
      {file && (
        <div className="flex items-center gap-3 rounded-2xl bg-surface-2 px-4 py-3" data-testid="check-file-chosen">
          <FileText className="size-5 shrink-0 text-ai-strong" aria-hidden />
          <span className="min-w-0 flex-1 truncate text-sm font-medium">{file.name}</span>
          <span className="text-xs text-text-2">{kb(file.size)}</span>
          <button
            type="button"
            aria-label="Убрать файл"
            onClick={() => {
              setFile(null);
              if (input.current) input.current.value = "";
            }}
            className="grid size-8 place-items-center rounded-full hover:bg-surface"
          >
            <X className="size-4" />
          </button>
        </div>
      )}
      {error && <p role="alert" className="rounded-xl bg-tag-coral px-3 py-2 text-sm text-tag-coral-fg">{error}</p>}
      <div className="flex flex-wrap items-center gap-3">
        <Button variant="ai" onClick={submit} loading={busy} disabled={!file}><FileSearch className="size-4" />{busy ? "Проверяю договор…" : "Проверить договор"}</Button>
        <span className="text-xs text-text-2" aria-live="polite">{busy ? "Проверяю договор, обычно это занимает до минуты" : "Стоит 5 вопросов из дневного лимита"}</span>
      </div>
      <p className="text-xs text-text-2">Исходный файл не сохраняется. Перед отправкой ИИ вы сможете проверить извлечённый и замаскированный текст, удалить лишние сведения или отменить отправку.</p>
    </div>
  );
}
