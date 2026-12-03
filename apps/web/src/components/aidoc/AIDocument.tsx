"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, ArrowLeft, Download, ShieldAlert, ShieldCheck } from "lucide-react";
import { AIPanel } from "@/components/constructor/AIPanel";
import { DocSheet } from "@/components/constructor/DocSheet";
import { Button, LinkButton } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { docHref } from "@/lib/aiSection";
import type { Citation } from "@/lib/ai";
import { useAuth } from "@/lib/auth";
import type { Edits, RenderedDoc } from "@/lib/template";

type Doc = { id: string; title: string; templateSlug: string; edits: Edits | null; checkFindings?: unknown };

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
  const [citations, setCitations] = useState<Citation[]>([]);
  const [previewFailed, setPreviewFailed] = useState(false);
  const [saveFailed, setSaveFailed] = useState(false);
  const previewSeq = useRef(0);
  const savedTitle = useRef("");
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
        if (d.templateSlug || d.checkFindings) {
          router.replace(docHref(d));
          return;
        }
        setDoc(d);
        setTitle(d.title);
        savedTitle.current = d.title;
        setEdits(d.edits ?? {});
      })
      .catch((e) => setFailed(e instanceof ApiError ? e.message : "Документ не открылся"));
  }, [user, id, router]);

  // Server-rendered preview of the blocks with the current edits; a stale
  // response (an older request finishing later) never overwrites a newer one.
  const loadPreview = useCallback(() => {
    const seq = ++previewSeq.current;
    api<{ document: RenderedDoc; citations?: Citation[] }>(`/documents/${id}/preview`, { method: "POST", json: { edits } })
      .then((r) => {
        if (seq !== previewSeq.current) return;
        setSheet(r.document);
        setCitations(r.citations ?? []);
        setPreviewFailed(false);
      })
      .catch(() => seq === previewSeq.current && setPreviewFailed(true));
  }, [id, edits]);
  useEffect(() => {
    if (!doc) return;
    const h = setTimeout(loadPreview, 120);
    return () => clearTimeout(h);
  }, [doc, loadPreview]);

  // Saves run one after another; a failure stays on screen until a save works.
  const save = useCallback(
    (patch: { title?: string; edits?: Edits }) => {
      const run = saving.current.then(async () => {
        try {
          await api(`/documents/${id}`, { method: "PATCH", json: patch });
          if (patch.title !== undefined) savedTitle.current = patch.title;
          setSaveFailed(false);
          return true;
        } catch {
          setSaveFailed(true);
          return false;
        }
      });
      saving.current = run;
      return run;
    },
    [id],
  );
  const changeEdits = (e: Edits) => {
    setEdits(e);
    save({ edits: e });
  };
  const commitTitle = () => {
    const t = title.trim();
    if (!t) {
      setTitle(savedTitle.current);
      return;
    }
    if (t !== savedTitle.current) save({ title: t });
  };

  const download = async () => {
    setBusy(true);
    try {
      // The file must match the screen: save the current state first.
      const t = title.trim() || savedTitle.current;
      if (!(await save({ title: t, edits }))) {
        toast("Не удалось сохранить изменения, файл не скачан. Попробуйте ещё раз", "error");
        return;
      }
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
              onBlur={commitTitle}
              onKeyDown={(e) => e.key === "Enter" && e.currentTarget.blur()}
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
          {saveFailed && (
            <p role="alert" className="flex flex-wrap items-center gap-3 rounded-2xl bg-[#fde3df] px-4 py-3 text-sm text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]">
              Последние изменения не сохранились.
              <button type="button" onClick={() => save({ title: title.trim() || savedTitle.current, edits })} className="font-semibold underline">Сохранить ещё раз</button>
            </p>
          )}
          {citations.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5 text-[13px]" aria-label="Ссылки на нормы в документе">
              <span className="mr-1 text-text-2">Ссылки на нормы:</span>
              {citations.map((c) => (
                <span
                  key={c.ref}
                  title={c.verified ? `${c.title}: есть в базе норм` : "Нормы нет в нашей базе: не подтверждено"}
                  className={c.verified ? "inline-flex items-center gap-1 rounded-full bg-[#dcf3e9] px-2.5 py-1 font-semibold text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]" : "inline-flex items-center gap-1 rounded-full bg-[#fde3df] px-2.5 py-1 font-semibold text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]"}
                >
                  {c.verified ? <ShieldCheck className="size-3.5" /> : <ShieldAlert className="size-3.5" />}
                  {c.ref}
                  {!c.verified && ", не подтверждено"}
                </span>
              ))}
            </div>
          )}
          <div className="rounded-3xl bg-surface-2/60 p-3 sm:p-8">
            {sheet ? (
              <DocSheet doc={sheet} highlight={highlight} />
            ) : previewFailed ? (
              <p role="alert" className="py-16 text-center text-text-2">Лист не загрузился. <button type="button" onClick={loadPreview} className="font-semibold text-accent-text underline">Повторить</button></p>
            ) : (
              <Skeleton className="h-[60vh]" />
            )}
          </div>
        </section>
        <AIPanel context={{ documentId: id }} roles={[]} doc={sheet} edits={edits} setEdits={changeEdits} setHighlight={setHighlight} />
      </div>
    </div>
  );
}
