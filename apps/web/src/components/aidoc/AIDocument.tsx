"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, ArrowLeft, Download } from "lucide-react";
import { AIPanel } from "@/components/constructor/AIPanel";
import { DocSheet } from "@/components/constructor/DocSheet";
import { Button, LinkButton } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import type { Edits, RenderedDoc } from "@/lib/template";

type Doc = { id: string; title: string; templateSlug: string; edits: Edits | null };

/**
 * Page of a document drafted by AI (no template): the sheet is rendered on the
 * server from the saved blocks; AI edits work as in the constructor and are
 * saved right away.
 */
export function AIDocument({ id }: { id: string }) {
  const { user, loading } = useAuth();
  const router = useRouter();
  const toast = useToast();
  const [doc, setDoc] = useState<Doc | null>(null);
  const [failed, setFailed] = useState("");
  const [title, setTitle] = useState("");
  const [edits, setEdits] = useState<Edits>({});
  const [sheet, setSheet] = useState<RenderedDoc | null>(null);
  const [highlight, setHighlight] = useState<Record<string, "add" | "change" | "remove">>({});
  const [busy, setBusy] = useState(false);
  const saving = useRef<Promise<unknown>>(Promise.resolve());

  useEffect(() => {
    if (!loading && !user) router.replace(`/login?next=${encodeURIComponent(`/d/${id}`)}`);
  }, [loading, user, id, router]);

  useEffect(() => {
    if (!user) return;
    api<{ document: Doc }>(`/documents/${id}`)
      .then(({ document: d }) => {
        if (d.templateSlug) {
          router.replace(`/c/${d.templateSlug}?doc=${d.id}`);
          return;
        }
        setDoc(d);
        setTitle(d.title);
        setEdits(d.edits ?? {});
      })
      .catch((e) => setFailed(e instanceof ApiError ? e.message : "Документ не открылся"));
  }, [user, id, router]);

  // Server-rendered preview of the blocks with the current edits.
  useEffect(() => {
    if (!doc) return;
    const h = setTimeout(() => {
      api<{ document: RenderedDoc }>(`/documents/${id}/preview`, { method: "POST", json: { edits } })
        .then((r) => setSheet(r.document))
        .catch(() => {});
    }, 120);
    return () => clearTimeout(h);
  }, [doc, edits, id]);

  const save = useCallback(
    (patch: { title?: string; edits?: Edits }) => {
      saving.current = saving.current.then(() =>
        api(`/documents/${id}`, { method: "PATCH", json: patch }).catch(() => toast("Не удалось сохранить", "error")),
      );
      return saving.current;
    },
    [id, toast],
  );
  const changeEdits = (e: Edits) => {
    setEdits(e);
    save({ edits: e });
  };

  const download = async () => {
    setBusy(true);
    try {
      await saving.current;
      const blob = await api<Blob>(`/documents/${id}/export?format=docx`);
      const url = URL.createObjectURL(blob);
      Object.assign(document.createElement("a"), { href: url, download: `${title || "Документ"}.docx` }).click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
      toast("Файл .docx скачан", "success");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось скачать", "error");
    } finally {
      setBusy(false);
    }
  };

  if (failed) {
    return (
      <div className="mx-auto flex max-w-lg flex-col items-center gap-4 px-4 py-24 text-center">
        <AlertTriangle className="size-10 text-danger" />
        <h1 className="font-display text-2xl font-bold">Документ не открылся</h1>
        <p className="text-text-2">{failed}</p>
        <LinkButton href="/account">В кабинет</LinkButton>
      </div>
    );
  }
  if (!doc) return <div className="mx-auto max-w-[1240px] px-4 py-10 sm:px-6"><Skeleton className="h-[70vh]" /></div>;

  return (
    <div className="flex min-h-[calc(100dvh-64px)] flex-col">
      <div className="sticky top-16 z-30 border-b border-line bg-bg/90 backdrop-blur-xl">
        <div className="mx-auto flex max-w-[1600px] flex-wrap items-center gap-3 px-4 py-3 sm:px-6">
          <Link href="/account" className="grid size-9 shrink-0 place-items-center rounded-full hover:bg-surface-2" aria-label="В кабинет"><ArrowLeft className="size-4" /></Link>
          <div className="min-w-0 flex-1">
            <input
              aria-label="Название документа"
              value={title}
              onChange={(e) => setTitle(e.target.value.slice(0, 200))}
              onBlur={() => title.trim() && title !== doc.title && save({ title: title.trim() })}
              className="w-full min-w-0 truncate rounded-md bg-transparent font-display text-base font-bold outline-none hover:bg-surface-2 focus:bg-surface-2 sm:text-lg"
            />
            <Tag tone="amber" className="h-5 px-2 text-[10px]">Составлено ИИ, юристом не проверено</Tag>
          </div>
          <Button size="sm" onClick={download} loading={busy}><Download className="size-4" />Скачать .docx</Button>
        </div>
      </div>
      <div className="mx-auto grid w-full max-w-[1600px] flex-1 gap-6 px-4 py-6 sm:px-6 lg:grid-cols-[minmax(0,1fr)_420px]">
        <section aria-label="Документ" className="flex min-w-0 flex-col gap-4">
          <div className="flex items-start gap-3 rounded-2xl border border-[#f3c66b]/60 bg-[#fbeccb]/50 px-4 py-3 text-[13px] leading-relaxed dark:bg-[#33280f]/40">
            <AlertTriangle className="mt-0.5 size-4 shrink-0 text-[#8a5a00] dark:text-[#f3c66b]" />
            <p>Документ составлен ИИ по вашему описанию и не проверен юристом. Проверьте условия и заполните пропуски «__________» перед подписанием.</p>
          </div>
          <div className="rounded-3xl bg-surface-2/60 p-3 sm:p-8">
            {sheet ? <DocSheet doc={sheet} highlight={highlight} /> : <Skeleton className="h-[60vh]" />}
          </div>
        </section>
        <AIPanel context={{ documentId: id }} roles={[]} doc={sheet} edits={edits} setEdits={changeEdits} setHighlight={setHighlight} />
      </div>
    </div>
  );
}
