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
import { cn } from "@/lib/cn";
import { applyOp } from "@/lib/edits";
import type { Edits, RenderedDoc } from "@/lib/template";
import { Glider } from "@/components/ui/Glider";

type Doc = { id: string; title: string; templateSlug: string; edits: Edits | null; body: { id: string; text?: string }[]; checkFindings?: Finding[]; checkDecisions?: Record<string, Decision> };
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
  const [saveFailed, setSaveFailed] = useState(false);
  const [busy, setBusy] = useState("");
  const saving = useRef<Promise<boolean>>(Promise.resolve(true));
  const previewSeq = useRef(0);

  useEffect(() => {
    if (!loading && !user) router.replace(`/login?next=${encodeURIComponent(`/check/${id}`)}`);
  }, [loading, user, id, router]);
  useEffect(() => {
    if (!user) return;
    api<{ document: Doc }>(`/documents/${id}`)
      .then(({ document: d }) => {
        if (!d.checkFindings) {
          router.replace(docHref(d));
          return;
        }
        setDoc(d);
        setEdits(d.edits ?? {});
        setDecisions(d.checkDecisions ?? {});
      })
      .catch((e) => setFailed(e instanceof ApiError ? e.message : "Проверка не открылась"));
  }, [user, id, router]);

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

  // Saves run one after another; decisions and edits go in one request, so
  // they can never diverge. A failure stays visible until a save works.
  const persist = useCallback(
    (nextEdits: Edits, nextDecisions: Record<string, Decision>) => {
      const run = saving.current.then(async () => {
        try {
          await api(`/documents/${id}/check`, { method: "PATCH", json: { decisions: nextDecisions, edits: nextEdits } });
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
      if (kind === "contract") download(await api<Blob>(`/documents/${id}/export?format=docx`), `${doc.title}.docx`);
      else download(await api<Blob>(`/documents/${id}/check.docx`), `Риски — ${doc.title}.docx`);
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
        {saveFailed && (
          <p role="alert" className="flex flex-wrap items-center gap-3 rounded-2xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">
            Последние решения не сохранились.
            <button type="button" onClick={() => persist(edits, decisions)} className="font-semibold underline">Сохранить ещё раз</button>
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
