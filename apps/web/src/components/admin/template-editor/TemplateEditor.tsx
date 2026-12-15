"use client";

import dynamic from "next/dynamic";
import Link from "next/link";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ArrowLeft, CheckCircle2, EyeOff, FileUp, HelpCircle, ListPlus, Rocket, Save, Send, Variable } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/cn";
import { statusLabels, type CheckResult, type VersionInfo, type VersionStatus } from "@/lib/adminTemplates";
import { withDefaults, type Data } from "@/lib/template";
import { addHintToLine, clauseInsertLine, HINT_PLACEHOLDER, clauseSnippetFor, conditionSnippet, declaredFields, fieldSnippet, joinSource, nextClauseId, splitSource, toEditorLine, type TemplateMeta } from "@/lib/templateSource";
import { Diagnostics } from "./Diagnostics";
import { MetaForm } from "./MetaForm";
import { PreviewPane } from "./PreviewPane";
import type { SourceEditorHandle } from "./SourceEditor";
import { Glider } from "@/components/ui/Glider";

const SourceEditor = dynamic(() => import("./SourceEditor").then((m) => m.SourceEditor), { ssr: false, loading: () => <Skeleton className="h-[560px]" /> });

type Loaded = { slug: string; publishedVersion: number | null; versions: VersionInfo[]; source: string };

export function TemplateEditor({ slug }: { slug: string }) {
  const { user } = useAuth();
  const toast = useToast();
  const isAdmin = user?.role === "admin";
  const [info, setInfo] = useState<Loaded | null>(null);
  const [loadError, setLoadError] = useState("");
  const [selected, setSelected] = useState<number>(0);
  const [meta, setMeta] = useState<TemplateMeta | null>(null);
  const [body, setBody] = useState("");
  const [dirty, setDirty] = useState(false);
  const [metaError, setMetaError] = useState("");
  const [tab, setTab] = useState<"text" | "meta">("text");
  const [check, setCheck] = useState<CheckResult | null>(null);
  const [checking, setChecking] = useState(false);
  const [testData, setTestData] = useState<Data>({});
  const [busy, setBusy] = useState("");
  const [confirmPublish, setConfirmPublish] = useState(false);
  const [confirmUnpublish, setConfirmUnpublish] = useState(false);
  const editor = useRef<SourceEditorHandle>(null);
  const fileInput = useRef<HTMLInputElement>(null);
  const seq = useRef(0);

  const latest = info?.versions[0]?.version ?? 0;
  const readOnly = selected !== latest;
  const selectedInfo = info?.versions.find((v) => v.version === selected);

  const applySource = (src: string) => {
    const parts = splitSource(src);
    setMeta(parts.meta);
    setBody(parts.body);
    setMetaError(parts.metaError ?? "");
    setDirty(false);
  };

  const load = useCallback(async (keepSelection = false) => {
    try {
      const r = await api<Loaded>(`/admin/templates/${slug}`);
      setInfo(r);
      if (!keepSelection) {
        setSelected(r.versions[0].version);
        applySource(r.source);
      }
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : "Ошибка");
    }
  }, [slug]);
  useEffect(() => {
    load();
  }, [load]);

  const selectVersion = async (v: number) => {
    if (dirty && !confirm("Несохранённые правки пропадут. Продолжить?")) return;
    try {
      // Fetch first: the label and the text must never show different versions.
      const r = await api<{ version: VersionInfo }>(`/admin/templates/${slug}/versions/${v}`);
      applySource(r.version.source ?? "");
      setSelected(v);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось открыть версию", "error");
    }
  };

  // With a broken description the whole source lives in the text editor.
  const source = useMemo(() => (metaError ? body : meta ? joinSource(meta, body) : ""), [meta, body, metaError]);

  // Live check + preview, 500 ms after typing stops.
  useEffect(() => {
    if (!meta) return;
    const my = ++seq.current;
    setChecking(true);
    const h = setTimeout(async () => {
      try {
        const r = await api<CheckResult>("/admin/templates/check", { method: "POST", json: { source, data: testData } });
        if (my !== seq.current) return;
        setCheck(r);
        if (r.template && Object.keys(testData).length === 0) setTestData(withDefaults(r.template, {}));
      } catch {
        /* keep last result */
      } finally {
        if (my === seq.current) setChecking(false);
      }
    }, 500);
    return () => clearTimeout(h);
  }, [source, testData, meta]);

  // Unsaved edits: warn on tab close/reload (beforeunload) and on in-app
  // links (Next.js client navigation does not fire beforeunload). The capture
  // listener runs before Link's handler; preventDefault stops navigation.
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    const onClick = (e: MouseEvent) => {
      const a = (e.target as HTMLElement | null)?.closest?.("a[href]") as HTMLAnchorElement | null;
      if (!a || a.target === "_blank" || a.origin !== window.location.origin) return;
      if (!confirm("Несохранённые правки пропадут. Уйти со страницы?")) {
        e.preventDefault();
        e.stopPropagation();
      }
    };
    window.addEventListener("beforeunload", warn);
    document.addEventListener("click", onClick, true);
    return () => {
      window.removeEventListener("beforeunload", warn);
      document.removeEventListener("click", onClick, true);
    };
  }, [dirty]);

  const errors = check?.diagnostics.filter((d) => !d.warning) ?? [];
  const fields = useMemo(() => declaredFields(body), [body]);

  const run = async (label: string, fn: () => Promise<unknown>, ok: string) => {
    setBusy(label);
    try {
      await fn();
      toast(ok, "success");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Ошибка", "error");
    } finally {
      setBusy("");
    }
  };
  const save = () =>
    run("save", async () => {
      await api(`/admin/templates/${slug}/versions`, { method: "POST", json: { source, baseVersion: latest } });
      await load();
    }, "Версия сохранена");
  const importFile = (file: File) =>
    run("import", async () => {
      if (file.size > 200_000) throw new Error("Выберите YAML-файл размером до 200 КБ");
      const source = await file.text();
      await api(`/admin/templates/${slug}/versions`, { method: "POST", json: { source, baseVersion: latest } });
      await load();
    }, "Файл сохранён как новый черновик. Его можно открыть в предпросмотре и отправить на проверку.");
  const setStatus = (status: VersionStatus) =>
    run(status, async () => {
      await api(`/admin/templates/${slug}/versions/${selected}/status`, { method: "POST", json: { status } });
      await load(true);
    }, status === "reviewed" ? "Отмечено: проверено юристом" : status === "review" ? "Отправлено на проверку" : "Статус: черновик");
  const publish = () =>
    run("publish", async () => {
      setConfirmPublish(false);
      // The unreviewed case is confirmed in a dialog first; the API requires the flag.
      await api(`/admin/templates/${slug}/publish`, { method: "POST", json: { version: selected, confirmUnreviewed: selectedInfo?.status !== "reviewed" } });
      await load(true);
    }, `Опубликована версия ${selected}`);
  const unpublish = () =>
    run("unpublish", async () => {
      setConfirmUnpublish(false);
      await api(`/admin/templates/${slug}/unpublish`, { method: "POST" });
      await load(true);
    }, "Шаблон снят с публикации");

  if (loadError) return <p role="alert" className="p-8 text-danger">{loadError}</p>;
  if (!info || !meta) return <div className="flex flex-col gap-4 p-8"><Skeleton className="h-10 w-80" /><Skeleton className="h-[560px]" /></div>;

  const st = selectedInfo ? statusLabels[selectedInfo.status] : null;
  return (
    <div className="flex flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-line px-5 py-4 sm:px-8">
        <Link href="/admin/templates" className="grid size-9 place-items-center rounded-full hover:bg-surface-2" aria-label="К списку шаблонов"><ArrowLeft className="size-4" /></Link>
        <div className="min-w-0">
          <h1 className="truncate font-display text-xl font-bold">{meta.title || slug}</h1>
          <p className="text-xs text-text-2">
            {slug} · {info.publishedVersion ? `опубликована версия ${info.publishedVersion}` : "не опубликован"}
          </p>
        </div>
        <div className="ml-auto flex flex-wrap items-center gap-2">
          <label className="sr-only" htmlFor="version-select">Версия</label>
          <select id="version-select" value={selected} onChange={(e) => selectVersion(Number(e.target.value))} className="h-9 rounded-lg border border-line-strong bg-surface px-2 text-sm">
            {info.versions.map((v) => (
              <option key={v.version} value={v.version}>
                Версия {v.version}{v.version === info.publishedVersion ? " (на сайте)" : ""}{v.version === latest ? " (последняя)" : ""}
              </option>
            ))}
          </select>
          {st && <Tag tone={st.tone} data-testid="version-status">{st.label}</Tag>}
          {!readOnly && (
            <>
              <input ref={fileInput} type="file" accept=".yaml,.yml" className="hidden" onChange={(e) => {
                const file = e.currentTarget.files?.[0];
                e.currentTarget.value = "";
                if (file) void importFile(file);
              }} />
              <Button size="sm" variant="secondary" disabled={dirty || !!busy} loading={busy === "import"} onClick={() => fileInput.current?.click()}><FileUp className="size-4" />Импортировать YAML</Button>
            </>
          )}
          {!readOnly && <Button size="sm" onClick={save} loading={busy === "save"} disabled={!dirty || errors.length > 0 || checking}><Save className="size-4" />Сохранить версию</Button>}
          {selectedInfo?.status === "draft" && <Button size="sm" variant="secondary" onClick={() => setStatus("review")} loading={busy === "review"} disabled={dirty}><Send className="size-4" />На проверку</Button>}
          {selectedInfo && selectedInfo.status !== "reviewed" && <Button size="sm" variant="secondary" onClick={() => setStatus("reviewed")} loading={busy === "reviewed"} disabled={dirty}><CheckCircle2 className="size-4" />Проверено</Button>}
          {isAdmin && selected !== info.publishedVersion && (
            <Button size="sm" variant="ai" onClick={() => (selectedInfo?.status === "reviewed" ? publish() : setConfirmPublish(true))} loading={busy === "publish"} disabled={dirty}><Rocket className="size-4" />Опубликовать эту версию</Button>
          )}
          {isAdmin && info.publishedVersion && <Button size="sm" variant="ghost" onClick={() => setConfirmUnpublish(true)} loading={busy === "unpublish"}><EyeOff className="size-4" />Снять с публикации</Button>}
        </div>
      </div>
      {readOnly && <p className="border-b border-line bg-surface-2/60 px-8 py-2 text-sm text-text-2">Это старая версия, только для просмотра. Правки делаются в последней версии.</p>}
      {metaError && (
        <p role="alert" className="border-b border-line bg-tag-amber/60 px-8 py-2 text-sm text-tag-amber-fg">
          Описание шаблона не удалось разобрать, поэтому весь текст открыт во вкладке «Текст шаблона». Исправьте ошибку по подсказке внизу.
        </p>
      )}

      <div className="grid gap-6 px-5 py-6 sm:px-8 xl:grid-cols-[minmax(0,1fr)_minmax(0,1fr)]">
        <section className="flex min-w-0 flex-col gap-4">
          <div role="tablist" className="relative flex gap-1 rounded-xl bg-surface-2/70 p-1">
            <Glider className="rounded-lg bg-surface shadow-soft" />
            {([["text", "Текст шаблона"], ["meta", "Описание"]] as const).map(([k, l]) => (
              <button key={k} role="tab" aria-selected={tab === k} onClick={() => setTab(k)} className={cn("relative h-9 flex-1 rounded-lg text-sm font-medium transition-colors", tab === k ? "text-text" : "text-text-2 hover:text-text")}>{l}</button>
            ))}
          </div>
          {tab === "meta" ? (
            <MetaForm meta={meta} readOnly={readOnly || !!metaError} onChange={(m) => { setMeta(m); setDirty(true); }} />
          ) : (
            <>
              {!readOnly && (
                <div className="flex flex-wrap items-center gap-2">
                  <label className="sr-only" htmlFor="insert-field">Вставить поле</label>
                  <select id="insert-field" value="" onChange={(e) => e.target.value && editor.current?.insert(fieldSnippet(e.target.value))} className="h-9 rounded-lg border border-line-strong bg-surface px-2 text-sm">
                    <option value="">Вставить поле…</option>
                    {fields.map((f) => <option key={f} value={f}>{f}</option>)}
                  </select>
                  <Button size="sm" variant="secondary" onClick={() => editor.current?.insert(conditionSnippet(fields[0] ?? "поле"))}><Variable className="size-4" />Вставить условие</Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      const ed = editor.current;
                      if (ed) ed.insertAfterLine(clauseInsertLine(body, ed.cursorLine()), clauseSnippetFor(nextClauseId(body)));
                    }}
                  >
                    <ListPlus className="size-4" />Вставить пункт
                  </Button>
                  <Button
                    size="sm"
                    variant="secondary"
                    onClick={() => {
                      const ed = editor.current;
                      if (!ed) return;
                      const n = ed.cursorLine();
                      const next = addHintToLine(ed.lineText(n));
                      if (next === null) toast("Поставьте курсор на строку пункта в разделе body без пояснения", "info");
                      else {
                        const at = next.lastIndexOf(HINT_PLACEHOLDER);
                        ed.replaceLine(n, next, [at, at + HINT_PLACEHOLDER.length]);
                      }
                    }}
                  >
                    <HelpCircle className="size-4" />Добавить пояснение
                  </Button>
                  <details className="relative ml-auto text-sm">
                    <summary className="cursor-pointer text-ai-strong hover:underline">Подсказка</summary>
                    <div className="absolute right-0 z-20 mt-2 w-80 rounded-2xl border border-line bg-surface p-4 text-caption leading-relaxed shadow-lift">
                      <p><code>{"{{поле}}"}</code> — подставить значение поля.</p>
                      <p><code>{"{{сумма|money}}"}</code> — сумма прописью; <code>|date</code> — дата словами.</p>
                      <p><code>{"{{#if поле}}…{{/if}}"}</code> — текст только если поле заполнено.</p>
                      <p><code>if: поле == значение</code> — показать пункт по условию.</p>
                      <p><code>{'hint: "…"'}</code> — пояснение «?» к пункту на сайте.</p>
                      <p className="mt-2 text-text-2">Подробно: docs/template-guide.md</p>
                    </div>
                  </details>
                </div>
              )}
              <SourceEditor ref={editor} value={body} readOnly={readOnly} onChange={(v) => { setBody(v); setDirty(true); }} />
            </>
          )}
          <Diagnostics
            items={(check?.diagnostics ?? []).map((d) => ({ ...d, message: d.message.replace(/^Строка \d+: /, ""), line: d.line > 0 ? (metaError ? d.line : toEditorLine(d.line)) : -1 }))}
            checking={checking}
            onGoto={(n) => {
              if (n === 0) return setTab("meta");
              setTab("text");
              setTimeout(() => editor.current?.gotoLine(n), 50);
            }}
          />
        </section>
        <PreviewPane doc={check?.document} template={check?.template} data={testData} setData={setTestData} />
      </div>

      <Modal open={confirmPublish} onClose={() => setConfirmPublish(false)} title="Опубликовать непроверенную версию?" footer={<><Button variant="ghost" onClick={() => setConfirmPublish(false)}>Отмена</Button><Button variant="ai" onClick={publish}>Опубликовать</Button></>}>
        <p className="text-text-2">Версия {selected} не проверена юристом. Отдельной пометки на сайте нет: у документов показывается общая оговорка, что сервис не заменяет консультацию юриста.</p>
      </Modal>
      <Modal open={confirmUnpublish} onClose={() => setConfirmUnpublish(false)} title="Снять шаблон с публикации?" footer={<><Button variant="ghost" onClick={() => setConfirmUnpublish(false)}>Отмена</Button><Button variant="danger" onClick={unpublish}>Снять</Button></>}>
        <p className="text-text-2">Шаблон пропадёт из каталога. Уже составленные по нему документы будут открываться как раньше.</p>
      </Modal>
    </div>
  );
}
