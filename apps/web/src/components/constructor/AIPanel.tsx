"use client";

import { useRef, useEffect, useMemo, useState } from "react";
import { Check, MessageSquare, ShieldAlert, ShieldCheck, Sparkles, Wand2, X, RotateCcw } from "lucide-react";
import { ChatPanel } from "@/components/ai/ChatPanel";
import { Button } from "@/components/ui/Button";
import { api, ApiError } from "@/lib/api";
import type { Citation } from "@/lib/ai";
import { cn } from "@/lib/cn";
import { wordDiff } from "@/lib/diff";
import { applyOp, type EditOp } from "@/lib/edits";
import Link from "next/link";
import type { Edits, RenderedBlock, RenderedDoc, Role } from "@/lib/template";
import { Glider } from "@/components/ui/Glider";

type Props = {
  /** What the server needs to find the document, without edits: a template
   * with data ({templateSlug, templateVersion, data}) or {documentId}. */
  context: Record<string, unknown>;
  /** Sides for «Чью сторону занять» (empty for AI-drafted documents). */
  roles: Role[];
  doc: RenderedDoc | null;
  edits: Edits;
  setEdits: (e: Edits) => void;
  setHighlight: (h: Record<string, "add" | "change" | "remove">) => void;
  className?: string;
  /** An instruction sent from outside the panel («Ваши условия»); a new id runs it once. */
  request?: { id: number; text: string };
  /** Called once the request has been taken, so a remount does not run it again. */
  onRequestHandled?: () => void;
  /** Reports when an answer is coming, so the questionnaire can wait for it. */
  onBusyChange?: (busy: boolean) => void;
};

type Proposal = EditOp & { status: "pending" | "accepted" | "rejected" };

const quick = ["Добавь пункт о конфиденциальности", "Сделай договор в пользу моей стороны", "Смягчи ответственность", "Проверь, чего не хватает"];

function plain(b?: RenderedBlock) {
  if (!b) return "";
  return (b.segments ?? []).map((s) => s.t).join("");
}

/** Mode C: AI chat about norms + AI editor with accept/reject diff. */
/** Scrolls the document to the clause a proposal touches (instantly under reduced motion). */
function showClause(id?: string) {
  const reduce = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  document.getElementById(`blk-${id}`)?.scrollIntoView({ behavior: reduce ? "auto" : "smooth", block: "center" });
}

export function AIPanel({ context, roles, doc, edits, setEdits, setHighlight, className, request, onRequestHandled, onBusyChange }: Props) {
  const [tab, setTab] = useState<"edit" | "chat">("edit");
  const [side, setSide] = useState<string>("neutral");
  const [instruction, setInstruction] = useState("");
  const [busy, setBusy] = useState(false);
  useEffect(() => onBusyChange?.(busy), [busy, onBusyChange]);
  useEffect(() => () => onBusyChange?.(false), [onBusyChange]); // unmounted mid-answer
  const [error, setError] = useState("");
  const [summary, setSummary] = useState("");
  const [citations, setCitations] = useState<Citation[]>([]);
  const [proposals, setProposals] = useState<Proposal[]>([]);
  const [quota, setQuota] = useState<{ remaining: number; limit: number } | null>(null);

  useEffect(() => {
    api<{ remaining: number; limit: number }>("/ai/quota").then(setQuota).catch(() => {});
  }, []);

  const blocks = useMemo(() => new Map((doc?.blocks ?? []).map((b) => [b.id, b])), [doc]);
  const docContext = { ...context, edits };

  useEffect(() => {
    const h: Record<string, "add" | "change" | "remove"> = {};
    for (const p of proposals) {
      if (p.status !== "pending") continue;
      if (p.op === "replace") h[p.id] = "change";
      if (p.op === "delete") h[p.id] = "remove";
      if (p.op === "insert" && p.after) h[p.after] = h[p.after] ?? "add";
    }
    setHighlight(h);
  }, [proposals, setHighlight]);
  useEffect(() => () => setHighlight({}), [setHighlight]);

  const run = async (text: string) => {
    const instr = text.trim();
    if (!instr || busy) return;
    setBusy(true);
    setError("");
    setSummary("");
    setProposals([]);
    try {
      const r = await api<{ summary: string; ops: EditOp[]; citations: Citation[]; remaining: number; limit: number }>("/ai/edit", {
        method: "POST",
        json: { ...docContext, instruction: instr, side },
      });
      setSummary(r.summary || (r.ops.length ? "" : "ИИ не нашёл, что изменить."));
      setCitations(r.citations ?? []);
      setProposals(r.ops.map((o) => ({ ...o, status: "pending" })));
      setQuota({ remaining: r.remaining, limit: r.limit });
      const first = r.ops[0];
      if (first) document.getElementById(`blk-${first.op === "insert" ? first.after : first.id}`)?.scrollIntoView({ behavior: "smooth", block: "center" });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "ИИ сейчас недоступен");
      api<{ remaining: number; limit: number }>("/ai/quota").then(setQuota).catch(() => {});
    } finally {
      setBusy(false);
    }
  };

  // «Ваши условия» from the questionnaire: shown in the instruction box and run.
  // While an answer is still coming the request waits (run() would drop it);
  // the effect runs again once busy is off.
  const handled = useRef<number | null>(null); // StrictMode runs effects twice
  useEffect(() => {
    if (!request || busy || handled.current === request.id) return;
    handled.current = request.id;
    onRequestHandled?.();
    setTab("edit");
    setInstruction(request.text);
    run(request.text);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [request?.id, busy]);

  const decide = (idx: number, accept: boolean) => {
    const p = proposals[idx];
    if (accept) setEdits(applyOp(edits, p));
    setProposals((ps) => ps.map((x, i) => (i === idx ? { ...x, status: accept ? "accepted" : "rejected" } : x)));
  };
  const acceptAll = () => {
    let e = edits;
    for (const p of proposals) if (p.status === "pending") e = applyOp(e, p);
    setEdits(e);
    setProposals((ps) => ps.map((x) => (x.status === "pending" ? { ...x, status: "accepted" } : x)));
  };
  const pending = proposals.filter((p) => p.status === "pending").length;
  const hasEdits = !!(edits.inserted?.length || edits.deleted?.length || Object.keys(edits.replaced ?? {}).length);

  return (
    <aside aria-label="ИИ-помощник" className={cn("flex max-h-[calc(100dvh-150px)] flex-col overflow-hidden rounded-2xl border border-line bg-surface shadow-soft lg:sticky lg:top-[140px]", className)}>
      <div className="flex items-center justify-between gap-2 border-b border-line px-4 py-3">
        <div className="flex items-center gap-2">
          <span className="grid size-8 place-items-center rounded-full bg-ai-strong text-surface"><Sparkles className="size-4" /></span>
          <div>
            <p className="font-semibold leading-tight">ИИ-помощник</p>
            <Link href="/ai" className="text-xs text-ai-strong hover:underline">Открыть полную версию</Link>
          </div>
        </div>
        {quota && <span className="rounded-full bg-ai-soft px-2.5 py-1 text-xs font-semibold text-ai-strong" data-testid="ai-quota">Осталось {quota.remaining} из {quota.limit}</span>}
      </div>
      <div role="tablist" className="relative flex gap-1 border-b border-line p-1.5">
        <Glider className="rounded-xl bg-ai-soft" />
        {([["edit", "Доработать", Wand2], ["chat", "Спросить", MessageSquare]] as const).map(([k, l, Icon]) => (
          <button key={k} role="tab" aria-selected={tab === k} onClick={() => setTab(k)} className={cn("relative flex h-9 flex-1 items-center justify-center gap-1.5 rounded-xl text-sm font-medium transition-colors", tab === k ? "text-ai-strong" : "text-text-2 hover:text-text")}><Icon className="size-4" />{l}</button>
        ))}
      </div>

      {tab === "chat" ? (
        <ChatPanel className="min-h-[420px] flex-1" document={docContext} onQuota={setQuota} examples={["Что обязательно должно быть в этом договоре?", "Какой максимальный испытательный срок?", "Чем рискует работодатель?"]} />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col gap-4 overflow-y-auto p-4">
          <fieldset className="flex flex-col gap-2">
            <legend className="mb-2 text-sm font-medium">Чью сторону занять</legend>
            <div className="flex flex-wrap gap-1.5">
              {[{ id: "neutral", label: "Нейтрально" }, ...roles.map((r) => ({ id: r.id, label: `В пользу: ${r.label.toLowerCase()}` }))].map((o) => (
                <button key={o.id} type="button" aria-pressed={side === o.id} onClick={() => setSide(o.id)} className={cn("h-8 rounded-full border px-3 text-caption font-medium transition-colors", side === o.id ? "border-ai-strong bg-ai-strong text-surface" : "border-line text-text-2 hover:text-text")}>{o.label}</button>
              ))}
            </div>
          </fieldset>
          <form onSubmit={(e) => { e.preventDefault(); run(instruction); }} className="flex flex-col gap-2">
            <label htmlFor="ai-instruction" className="text-sm font-medium">Что изменить?</label>
            <textarea id="ai-instruction" value={instruction} onChange={(e) => setInstruction(e.target.value)} maxLength={500} rows={3} placeholder="Например: сделай в пользу работодателя" className="resize-none rounded-xl border border-line-strong bg-surface px-3.5 py-2.5 text-ui outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" />
            <div className="flex flex-wrap gap-1.5">
              {quick.map((q) => (
                <button key={q} type="button" onClick={() => { setInstruction(q); run(q); }} disabled={busy} className="rounded-full bg-surface-2 px-3 py-1.5 text-xs text-text-2 transition-colors hover:text-text disabled:opacity-50">{q}</button>
              ))}
            </div>
            <Button type="submit" variant="ai" loading={busy} disabled={!instruction.trim()} className="mt-1"><Sparkles className="size-4" />Предложить правки</Button>
          </form>

          {error && <p role="alert" className="rounded-xl bg-tag-coral px-3 py-2 text-sm text-tag-coral-fg">{error}</p>}
          {busy && (
            <div className="flex flex-col gap-2">
              <p role="status" className="flex items-center gap-2 text-sm text-text-2"><span className="thinking-dots" aria-hidden><i /><i /><i /></span>Готовлю правки</p>
              {[0, 1].map((i) => <div key={i} className="skeleton h-24 rounded-xl" aria-hidden />)}
            </div>
          )}

          {(summary || proposals.length > 0) && (
            <section aria-label="Предложенные правки" className="flex flex-col gap-3">
              {summary && <p className="animate-fade rounded-xl bg-ai-soft/60 px-3.5 py-2.5 text-sm">{summary}</p>}
              {proposals.map((p, i) => {
                const before = p.op !== "insert" ? plain(blocks.get(p.id)) : "";
                return (
                  <article key={i} style={{ animationDelay: `${i * 70}ms` }} className={cn("animate-fade flex flex-col gap-2.5 rounded-xl border p-3.5 text-sm transition-opacity", p.status === "pending" ? "border-line" : "border-transparent bg-surface-2/50 opacity-70")}
>
                    <div className="flex items-center justify-between">
                      <span className={cn("rounded-full px-2 py-0.5 text-xs font-semibold", p.op === "insert" && "bg-tag-green text-tag-green-fg", p.op === "replace" && "bg-tag-blue text-tag-blue-fg", p.op === "delete" && "bg-tag-coral text-tag-coral-fg")}>
                        {p.op === "insert" ? "Новый пункт" : p.op === "replace" ? "Изменение" : "Удаление"}
                      </span>
                      <span className="flex items-center gap-3">
                        {p.status !== "pending" && <span className="text-xs text-text-2">{p.status === "accepted" ? "Принято" : "Отклонено"}</span>}
                        {/* An explicit control (keyboard-reachable) instead of scrolling on hover or card click. */}
                        <button type="button" onClick={() => showClause(p.op === "insert" ? p.after : p.id)} className="text-xs font-medium text-ai-strong underline-offset-4 hover:underline">
                          Показать в документе
                        </button>
                      </span>
                    </div>
                    <p className="font-serif leading-relaxed">
                      {p.op === "replace"
                        ? wordDiff(before, p.text ?? "").map((d, j) => <span key={j} className={cn(d.type === "add" && "rounded bg-tag-green text-tag-green-fg", d.type === "del" && "rounded bg-tag-coral text-tag-coral-fg line-through")}>{d.text}</span>)
                        : p.op === "delete"
                          ? <span className="rounded bg-tag-coral text-tag-coral-fg line-through">{before}</span>
                          : <span className="rounded bg-tag-green text-tag-green-fg">{p.text}</span>}
                    </p>
                    {p.reason && <p className="text-xs leading-relaxed text-text-2">{p.reason}</p>}
                    {p.status === "pending" && (
                      <div className="flex gap-2">
                        <Button size="sm" variant="secondary" onClick={() => decide(i, true)} className="h-8 flex-1 border-success/40 text-success"><Check className="size-4" />Принять</Button>
                        <Button size="sm" variant="ghost" onClick={() => decide(i, false)} className="h-8 flex-1"><X className="size-4" />Отклонить</Button>
                      </div>
                    )}
                  </article>
                );
              })}
              {pending > 1 && <Button size="sm" variant="ai" onClick={acceptAll}><Check className="size-4" />Принять все ({pending})</Button>}
              {!!citations.length && (
                <div className="flex flex-wrap gap-1.5">
                  {citations.map((c) => (
                    <span key={c.ref} className={cn("inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold", c.verified ? "bg-tag-green text-tag-green-fg" : "bg-tag-coral text-tag-coral-fg")}>
                      {c.verified ? <ShieldCheck className="size-3.5" /> : <ShieldAlert className="size-3.5" />}{c.ref}{!c.verified && ", не подтверждено"}
                    </span>
                  ))}
                </div>
              )}
            </section>
          )}
          {hasEdits && (
            <button onClick={() => { if (confirm("Убрать все принятые правки ИИ и вернуть текст шаблона?")) setEdits({}); }} className="flex items-center gap-1.5 self-start text-xs text-text-2 hover:text-danger"><RotateCcw className="size-3.5" />Сбросить все правки ИИ</button>
          )}
          <p className="mt-auto text-xs leading-relaxed text-text-2">ИИ предлагает правки, вы решаете. Сервис не заменяет консультацию юриста.</p>
        </div>
      )}
    </aside>
  );
}
