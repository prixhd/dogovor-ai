"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AlertTriangle, ArrowLeft, Download, Table2 } from "lucide-react";
import { AICheckWarning } from "./AICheckWarning";
import { CheckEdits } from "./CheckEdits";
import { RiskTable } from "./RiskTable";
import { Button, LinkButton } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { docHref } from "@/lib/aiSection";
import { useAuth } from "@/lib/auth";
import { findingToOp, revertOp, type Decision, type Finding } from "@/lib/check";
import { checkDraftKey, readCheckDraft, sameCheckChanges, writeCheckDraft, type CheckChanges, type PendingCheck } from "@/lib/checkDraft";
import { cn } from "@/lib/cn";
import { onSignOut } from "@/lib/drafts";
import { applyOp } from "@/lib/edits";
import type { Edits, RenderedDoc } from "@/lib/template";
import { Glider } from "@/components/ui/Glider";

type Doc = { id: string; title: string; templateSlug: string; updatedAt: string; edits: Edits | null; body: { id: string; text?: string }[]; checkFindings?: Finding[]; checkDecisions?: Record<string, Decision> };
type Tab = "table" | "edits";

function download(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob);
  Object.assign(document.createElement("a"), { href: url, download: name }).click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}

/** Result of a contract check: risk table or the contract with proposed edits. */
export function CheckResult({ id }: { id: string }) {
  const { user, loading } = useAuth();
  const router = useRouter();
  const toast = useToast();
  const [doc, setDoc] = useState<Doc | null>(null);
  const [failed, setFailed] = useState("");
  const [tab, setTab] = useState<Tab>("table");
  const [edits, setEdits] = useState<Edits>({});
  const [decisions, setDecisions] = useState<Record<string, Decision>>({});
  const [sheet, setSheet] = useState<RenderedDoc | null>(null);
  const [highlight, setHighlight] = useState<Record<string, "add" | "change" | "remove">>({});
  const [saveFailed, setSaveFailed] = useState("");
  const [conflict, setConflict] = useState(false);
  const updatedAt = useRef<string | undefined>(undefined);
  const [busy, setBusy] = useState("");
  const saving = useRef<Promise<boolean>>(Promise.resolve(true));
  const previewSeq = useRef(0);

  useEffect(() => {
    if (!loading && !user) router.replace(`/login?next=${encodeURIComponent(`/check/${id}`)}`);
  }, [loading, user, id, router]);

  // Server-rendered contract with the accepted edits; stale responses are ignored.
  useEffect(() => {
    if (!doc) return;
    const seq = ++previewSeq.current;
    const h = setTimeout(() => {
      api<{ document: RenderedDoc }>(`/documents/${id}/preview`, { method: "POST", json: { edits } })
        .then((r) => seq === previewSeq.current && setSheet(r.document))
        .catch(() => {});
    }, 100);
    return () => clearTimeout(h);
  }, [doc, edits, id]);

  const findings = useMemo(() => doc?.checkFindings ?? [], [doc]);
  const blocks = useMemo(() => Object.fromEntries((doc?.body ?? []).map((b) => [b.id, b.text ?? ""])), [doc]);
  const counts = useMemo(() => ({ high: findings.filter((f) => f.severity === "high").length, medium: findings.filter((f) => f.severity === "medium").length, low: findings.filter((f) => f.severity === "low").length }), [findings]);

  const draftKey = user ? checkDraftKey(user.id, id) : null;
  const pending = useRef<PendingCheck | null>(null);
  const conflicted = useRef(false);
  const activeDocument = useRef<string | null>(null);
  const [unprotected, setUnprotected] = useState(false);
  const [savingChanges, setSavingChanges] = useState(false);

  const updateDraft = useCallback((draft: PendingCheck | null) => {
    pending.current = draft;
    if (draftKey) {
      const written = writeCheckDraft(draftKey, draft);
      setUnprotected(!!draft && !written);
    }
    setSavingChanges(!!draft);
  }, [draftKey]);

  const markConflict = useCallback(() => {
    conflicted.current = true;
    setConflict(true);
    setSaveFailed("На сервере есть более новая версия. Сохраните восстановленные правки отдельной копией.");
  }, []);

  const persist = useCallback((nextEdits: Edits, nextDecisions: Record<string, Decision>) => {
    const changes: CheckChanges = { edits: nextEdits, decisions: nextDecisions };
    const revision = pending.current?.revision ?? updatedAt.current;
    if (!revision) return Promise.resolve(false);

    updateDraft({ revision, changes, inFlight: pending.current?.inFlight });
    const run = saving.current.then(async () => {
      if (conflicted.current || activeDocument.current !== draftKey) return false;
      const latest = pending.current;
      if (!latest) return true;
      if (!sameCheckChanges(latest.changes, changes)) return false;
      updateDraft({ ...latest, inFlight: changes });
      const acknowledge = (document: Doc) => {
        if (activeDocument.current !== draftKey) return false;
        updatedAt.current = document.updatedAt;
        const remaining = pending.current;
        updateDraft(remaining && !sameCheckChanges(remaining.changes, changes)
          ? { revision: document.updatedAt, changes: remaining.changes }
          : null);
        setSaveFailed("");
        return true;
      };
      try {
        const { document } = await api<{ document: Doc }>(`/documents/${id}/check`, {
          method: "PATCH",
          json: { ...changes, updatedAt: latest.revision },
        });
        return acknowledge(document);
      } catch (error) {
        if (activeDocument.current !== draftKey) return false;
        if (error instanceof ApiError && error.code === "document_conflict") {
          // A request interrupted by reload can commit between the new page's
          // GET and PATCH. Treat the same server state as a successful save.
          const current = await api<{ document: Doc }>(`/documents/${id}`).catch(() => null);
          if (activeDocument.current !== draftKey) return false;
          const d = current?.document;
          if (d && sameCheckChanges(changes, { edits: d.edits ?? {}, decisions: d.checkDecisions ?? {} })) {
            return acknowledge(d);
          }
          markConflict();
        } else {
          setSaveFailed(error instanceof ApiError ? error.message : "Последние изменения не сохранились.");
        }
        setSavingChanges(false);
        return false;
      }
    });
    saving.current = run;
    return run;
  }, [draftKey, id, markConflict, updateDraft]);

  useEffect(() => {
    if (!draftKey) return;
    let active = true;
    activeDocument.current = draftKey;
    const deactivate = () => {
      active = false;
      activeDocument.current = null;
    };
    const unsubscribe = onSignOut(deactivate);
    api<{ document: Doc }>(`/documents/${id}`)
      .then(({ document: d }) => {
        if (!active) return;
        if (!d.checkFindings) {
          router.replace(docHref(d));
          return;
        }
        const server = { edits: d.edits ?? {}, decisions: d.checkDecisions ?? {} };
        const draft = readCheckDraft(draftKey);
        updatedAt.current = d.updatedAt;
        setDoc(d);
        if (!draft || sameCheckChanges(draft.changes, server)) {
          if (draft) updateDraft(null);
          setEdits(server.edits);
          setDecisions(server.decisions);
          return;
        }
        setEdits(draft.changes.edits);
        setDecisions(draft.changes.decisions);
        if (draft.revision !== d.updatedAt && (!draft.inFlight || !sameCheckChanges(draft.inFlight, server))) {
          updateDraft(draft);
          setSavingChanges(false);
          markConflict();
          return;
        }
        void persist(draft.changes.edits, draft.changes.decisions);
      })
      .catch((e) => {
        if (active) setFailed(e instanceof ApiError ? e.message : "Проверка не открылась");
      });
    return () => { deactivate(); unsubscribe(); };
  }, [draftKey, id, router, persist, markConflict, updateDraft]);

  useEffect(() => {
    if (!unprotected) return;
    const confirmLeave = (event: BeforeUnloadEvent) => {
      event.preventDefault();
      event.returnValue = "";
    };
    window.addEventListener("beforeunload", confirmLeave);
    return () => window.removeEventListener("beforeunload", confirmLeave);
  }, [unprotected]);

  const copy = async () => {
    setBusy("copy");
    try {
      const { document } = await api<{ document: Doc }>(`/documents/${id}/duplicate`, { method: "POST", json: { edits, decisions } });
      updateDraft(null);
      router.push(docHref(document));
    } catch (error) {
      setSaveFailed(error instanceof ApiError ? error.message : "Не удалось сохранить копию. Правки остались на экране.");
    } finally {
      setBusy("");
    }
  };

  const decide = (i: number, d: Decision | null) => {
    const f = findings[i];
    const op = findingToOp(f, i);
    let nextEdits = edits;
    if (d === "accepted" && op) nextEdits = applyOp(edits, op);
    // Undoing an accepted finding restores the original paragraph.
    if (d === null && decisions[String(i)] === "accepted" && op) nextEdits = revertOp(edits, op);
    const nextDecisions = { ...decisions };
    if (d) nextDecisions[String(i)] = d;
    else delete nextDecisions[String(i)];
    setEdits(nextEdits);
    setDecisions(nextDecisions);
    persist(nextEdits, nextDecisions);
  };
  const focus = (i: number, scroll: boolean) => {
    const f = findings[i];
    if (!f) return;
    setHighlight({ [f.block]: f.op === "delete" ? "remove" : f.op === "insert" ? "add" : "change" });
    if (scroll) document.getElementById(`blk-${f.block}`)?.scrollIntoView({ behavior: "smooth", block: "center" });
  };

  const get = async (kind: "contract" | "table") => {
    if (!doc) return;
    setBusy(kind);
    try {
      // The file must match the screen: save the current state (it also
      // retries after an earlier failed save) before downloading.
      if (!(await persist(edits, decisions))) {
        toast("Не удалось сохранить правки, файл не скачан. Попробуйте ещё раз", "error");
        return;
      }
      const revision = encodeURIComponent(updatedAt.current ?? "");
      if (kind === "contract") download(await api<Blob>(`/documents/${id}/export?format=docx&updatedAt=${revision}`), `${doc.title}.docx`);
      else download(await api<Blob>(`/documents/${id}/check.docx?updatedAt=${revision}`), `Риски — ${doc.title}.docx`);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось скачать", "error");
    } finally {
      setBusy("");
    }
  };

  if (failed) {
    return (
      <div className="mx-auto flex max-w-lg flex-col items-center gap-4 px-4 py-24 text-center">
        <AlertTriangle className="size-10 text-danger" />
        <h1 className="font-display text-2xl font-bold">Проверка не открылась</h1>
        <p className="text-text-2">{failed}</p>
        <LinkButton href="/check">Проверить другой договор</LinkButton>
      </div>
    );
  }
  if (!doc) return <div className="mx-auto max-w-[1240px] px-4 py-10 sm:px-6"><Skeleton className="h-[70vh]" /></div>;

  const tabs: [Tab, string][] = [["table", "Таблица рисков"], ["edits", "Правки в договоре"]];
  return (
    <div className="flex min-h-[calc(100dvh-64px)] flex-col">
      <div className="sticky top-16 z-30 border-b border-line bg-bg/90 backdrop-blur-xl">
        <div className="mx-auto flex max-w-[1600px] flex-wrap items-center gap-3 px-4 py-3 sm:px-6">
          <Link href="/account" className="grid size-9 shrink-0 place-items-center rounded-full hover:bg-surface-2" aria-label="В кабинет"><ArrowLeft className="size-4" /></Link>
          <div className="min-w-0 flex-1">
            <h1 className="truncate font-display text-base font-bold sm:text-lg">{doc.title}</h1>
            <Tag tone="amber" className="h-5 px-2 text-2xs">Проверено ИИ, юристом не проверено</Tag>
          </div>
          <Button size="sm" variant="secondary" onClick={() => get("table")} loading={busy === "table"}><Table2 className="size-4" />Скачать таблицу</Button>
          <Button size="sm" onClick={() => get("contract")} loading={busy === "contract"}><Download className="size-4" />Скачать договор с правками</Button>
        </div>
      </div>
      <div className="mx-auto flex w-full max-w-[1600px] flex-1 flex-col gap-5 px-4 py-6 sm:px-6">
        <div className="flex flex-wrap items-center gap-2 text-sm" data-testid="check-summary">
          <span className="font-semibold">Найдено рисков: {findings.length}</span>
          <Tag tone="coral">Высокий: {counts.high}</Tag>
          <Tag tone="amber">Средний: {counts.medium}</Tag>
          <Tag tone="gray">Низкий: {counts.low}</Tag>
        </div>
        <AICheckWarning className="self-start" />
        {savingChanges && !conflict && <p role="status" className="text-sm text-text-2">Сохраняем правки…</p>}
        {unprotected && <p role="alert" className="text-sm text-danger">Браузер не смог сохранить копию правок. Дождитесь сохранения перед обновлением страницы.</p>}
        {saveFailed && (
          <p role="alert" className="flex flex-wrap items-center gap-3 rounded-2xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">
            {saveFailed}
            {conflict
              ? <button type="button" disabled={!!busy} onClick={copy} className="font-semibold underline">Сохранить отдельную копию</button>
              : <button type="button" onClick={() => persist(edits, decisions)} className="font-semibold underline">Сохранить ещё раз</button>}
          </p>
        )}
        <div role="tablist" aria-label="Вид результата" className="relative flex gap-1 self-start rounded-full border border-line bg-surface p-1">
          <Glider className="rounded-full bg-ai-strong" />
          {tabs.map(([k, label]) => (
            <button
              key={k}
              type="button"
              role="tab"
              id={`check-tab-${k}`}
              aria-selected={tab === k}
              aria-controls={`check-panel-${k}`}
              tabIndex={tab === k ? 0 : -1}
              onClick={() => setTab(k)}
              onKeyDown={(e) => {
                if (e.key === "ArrowRight" || e.key === "ArrowLeft") {
                  const next = k === "table" ? "edits" : "table";
                  setTab(next);
                  document.getElementById(`check-tab-${next}`)?.focus();
                }
              }}
              className={cn("relative h-10 rounded-full px-4 text-sm font-medium transition-colors", tab === k ? "text-surface" : "text-text-2 hover:text-text")}
            >
              {label}
            </button>
          ))}
        </div>
        <div role="tabpanel" id="check-panel-table" aria-labelledby="check-tab-table" hidden={tab !== "table"}>
          <RiskTable findings={findings} blocks={blocks} />
        </div>
        <div role="tabpanel" id="check-panel-edits" aria-labelledby="check-tab-edits" hidden={tab !== "edits"}>
          <CheckEdits findings={findings} decisions={decisions} sheet={sheet} highlight={highlight} onFocus={focus} onDecide={decide} />
        </div>
      </div>
    </div>
  );
}
