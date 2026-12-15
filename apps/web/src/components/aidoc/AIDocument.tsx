"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useRef, useState } from "react";
import { AlertTriangle, ArrowLeft, Download, ShieldAlert, ShieldCheck } from "lucide-react";
import { AIPanel } from "@/components/constructor/AIPanel";
import { useProposals } from "@/components/constructor/useProposals";
import { DocSheet } from "@/components/constructor/DocSheet";
import { Button, LinkButton } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { docHref } from "@/lib/aiSection";
import type { Citation } from "@/lib/ai";
import { useAuth } from "@/lib/auth";
import type { Edits, RenderedDoc } from "@/lib/template";

type Doc = { id: string; title: string; templateSlug: string; updatedAt: string; edits: Edits | null; checkFindings?: unknown };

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
  const ai = useProposals(edits);
  const [sheet, setSheet] = useState<RenderedDoc | null>(null);
  const [citations, setCitations] = useState<Citation[]>([]);
  const [previewFailed, setPreviewFailed] = useState(false);
  const [saveFailed, setSaveFailed] = useState("");
  const [conflict, setConflict] = useState(false);
  const [copying, setCopying] = useState(false);
  const updatedAt = useRef<string | undefined>(undefined);
  const previewSeq = useRef(0);
  const savedTitle = useRef("");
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
        updatedAt.current = d.updatedAt;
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
          const { document } = await api<{ document: Doc }>(`/documents/${id}`, { method: "PATCH", json: { ...patch, updatedAt: updatedAt.current } });
          updatedAt.current = document.updatedAt;
          if (patch.title !== undefined) savedTitle.current = patch.title;
          setSaveFailed("");
          setConflict(false);
          return true;
        } catch (error) {
          setSaveFailed(error instanceof ApiError ? error.message : "Последние изменения не сохранились.");
          setConflict(error instanceof ApiError && error.code === "document_conflict");
          return false;
        }
      });
      saving.current = run;
      return run;
    },
    [id],
  );
  const copy = async () => {
    setCopying(true);
    try {
      const { document } = await api<{ document: Doc }>(`/documents/${id}/duplicate`, { method: "POST", json: { title: title.trim() || savedTitle.current, edits } });
      router.push(docHref(document));
    } catch (error) {
      setSaveFailed(error instanceof ApiError ? error.message : "Не удалось сохранить копию. Правки остались на экране.");
    } finally {
      setCopying(false);
    }
  };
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
      const query = new URLSearchParams({ format: "docx", updatedAt: updatedAt.current ?? "" });
      const blob = await api<Blob>(`/documents/${id}/export?${query}`);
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
              className="w-full min-w-0 truncate rounded-lg bg-transparent font-display text-base font-bold outline-none hover:bg-surface-2 focus:bg-surface-2 sm:text-lg"
            />
            <Tag tone="amber" className="h-5 px-2 text-2xs">Составлено ИИ, юристом не проверено</Tag>
          </div>
          <Button size="sm" onClick={download} loading={busy}><Download className="size-4" />Скачать .docx</Button>
        </div>
      </div>
      <div className="mx-auto grid w-full max-w-[1600px] flex-1 gap-6 px-4 py-6 sm:px-6 lg:grid-cols-[minmax(0,1fr)_420px]">
        <section aria-label="Документ" className="flex min-w-0 flex-col gap-4">
          <div className="flex items-start gap-3 rounded-2xl border border-tag-amber-fg/30 bg-tag-amber/50 px-4 py-3 text-caption leading-relaxed">
            <AlertTriangle className="mt-0.5 size-4 shrink-0 text-tag-amber-fg" />
            <p>Документ составлен ИИ по вашему описанию и не проверен юристом. Проверьте условия и заполните пропуски «__________» перед подписанием.</p>
          </div>
          {saveFailed && (
            <p role="alert" className="flex flex-wrap items-center gap-3 rounded-2xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">
              {saveFailed}
              {conflict
                ? <button type="button" disabled={copying} onClick={copy} className="font-semibold underline">Сохранить отдельную копию</button>
                : <button type="button" onClick={() => save({ title: title.trim() || savedTitle.current, edits })} className="font-semibold underline">Сохранить ещё раз</button>}
            </p>
          )}
          {citations.length > 0 && (
            <div className="flex flex-wrap items-center gap-1.5 text-caption" aria-label="Ссылки на нормы в документе">
              <span className="mr-1 text-text-2">Ссылки на нормы:</span>
              {citations.map((c) => (
                <span
                  key={c.ref}
                  title={c.verified ? `${c.title}: есть в базе норм` : "Нормы нет в нашей базе: не подтверждено"}
                  className={c.verified ? "inline-flex items-center gap-1 rounded-full bg-tag-green px-2.5 py-1 font-semibold text-tag-green-fg" : "inline-flex items-center gap-1 rounded-full bg-tag-coral px-2.5 py-1 font-semibold text-tag-coral-fg"}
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
              <DocSheet doc={sheet} highlight={ai.highlight} />
            ) : previewFailed ? (
              <p role="alert" className="py-16 text-center text-text-2">Лист не загрузился. <button type="button" onClick={loadPreview} className="font-semibold text-accent-text underline">Повторить</button></p>
            ) : (
              <Skeleton className="h-[60vh]" />
            )}
          </div>
        </section>
        <AIPanel context={{ documentId: id }} roles={[]} doc={sheet} edits={edits} setEdits={changeEdits} proposals={ai.proposals} setProposals={ai.setProposals} />
      </div>
    </div>
  );
}
