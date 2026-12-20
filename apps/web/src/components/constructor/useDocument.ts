"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api, ApiError } from "@/lib/api";
import type { Data, Edits, RenderedDoc, Template } from "@/lib/template";
import { withDefaults } from "@/lib/template";
import { documentDraftKey, draftKey, loadDraft, onDraftsCleared, onSignOut, saveDraft } from "@/lib/drafts";

export type SavedDoc = { id: string; title: string; templateSlug: string; templateVersion: number; data: Data; edits: Edits; updatedAt: string; draft?: boolean };

/** State of the autosave to the account, for the toolbar. */
export type AutosaveState = "idle" | "saving" | "saved" | "error" | "conflict";

type Options = {
  /** Signed in: changes are saved to the account (owner, 09.12). */
  autosave?: boolean;
  /** Pause after the last change before saving. */
  autosaveMs?: number;
  authLoading?: boolean;
  fromAI?: boolean;
};

const snapshot = (data: Data, edits: Edits, title: string) => JSON.stringify({ data, edits, title });

/**
 * Holds questionnaire data + accepted edits, autosaves the draft in the
 * browser (and, signed in, to the account as a draft document) and keeps a
 * debounced server-rendered preview in sync.
 */
export function useDocument(t: Template, docId: string | null, { autosave = false, autosaveMs = 1500, authLoading = false, fromAI = false }: Options = {}) {
  const [data, setData] = useState<Data>(() => withDefaults(t, {}));
  const [edits, setEdits] = useState<Edits>({});
  const [savedId, setSavedId] = useState<string | null>(docId);
  const [title, setTitle] = useState(t.title);
  const [doc, setDoc] = useState<RenderedDoc | null>(null);
  const [errors, setErrors] = useState<Record<string, string>>({});
  // Required fields left empty: shown, never blocking (blank lines in the document).
  const [missing, setMissing] = useState<string[]>([]);
  const [ready, setReady] = useState(false);
  const [loadError, setLoadError] = useState("");
  // The last preview request failed (not aborted): the sheet says so and offers a retry.
  const [previewFailed, setPreviewFailed] = useState(false);
  const [previewTry, setPreviewTry] = useState(0);
  const seq = useRef(0);
  const [autosaved, setAutosaved] = useState<AutosaveState>("idle");
  const [localSaved, setLocalSaved] = useState<boolean | null>(null);
  const [saveTry, setSaveTry] = useState(0);
  const blocked = useRef(false);
  const generation = useRef(0);
  const [draftVersionMismatch, setDraftVersionMismatch] = useState<number>();
  const savedIdRef = useRef<string | null>(docId);
  const updatedAt = useRef<string | undefined>(undefined);
  // What the account holds: an unchanged form is not saved. Without a saved
  // document that is the empty form, so a browser draft (typed before signing
  // in) moves to the account.
  const lastSaved = useRef(snapshot(withDefaults(t, {}), {}, t.title));

  // Initial load: saved document (by id) or the browser draft.
  useEffect(() => {
    if (authLoading) return;
    let cancelled = false;
    (async () => {
      if (docId) {
        try {
          const r = await api<{ document: SavedDoc }>(`/documents/${docId}`);
          if (cancelled) return;
          if (r.document.templateSlug !== t.slug) {
            // Never load (and later autosave over) a document of another template.
            setLoadError("Документ составлен не по этому шаблону");
            return;
          }
          const local = loadDraft(documentDraftKey(t.slug, docId)) ?? loadDraft(t.slug);
          const restore = local?.docId === docId && (local.pending || local.updatedAt === r.document.updatedAt) &&
            (local.templateVersion === undefined || local.templateVersion === t.version);
          if (restore && local.updatedAt !== r.document.updatedAt) {
            blocked.current = true;
            setAutosaved("conflict");
          }
          setData(withDefaults(t, restore ? local.data as Data : r.document.data));
          setEdits(restore ? (local.edits as Edits) : (r.document.edits ?? {}));
          setTitle(restore ? (local.title ?? r.document.title) : r.document.title);
          setSavedId(r.document.id);
          savedIdRef.current = r.document.id;
          updatedAt.current = restore ? local.updatedAt : r.document.updatedAt;
          lastSaved.current = snapshot(withDefaults(t, r.document.data), r.document.edits ?? {}, r.document.title);
        } catch (e) {
          setLoadError(e instanceof Error ? e.message : "Не удалось открыть документ");
        }
      } else {
        // A new form: autosave must not patch the document opened before.
        savedIdRef.current = null;
        updatedAt.current = undefined;
        lastSaved.current = snapshot(withDefaults(t, {}), {}, t.title);
        const shortcut = loadDraft(t.slug);
        const d = shortcut?.docId && !shortcut.pending
          ? loadDraft(documentDraftKey(t.slug, shortcut.docId)) ?? shortcut
          : shortcut;
        if (d) {
          setData(withDefaults(t, d.data as Data));
          setEdits((d.edits as Edits) ?? {});
          if (autosave && d.docId && d.updatedAt && (d.templateVersion === undefined || d.templateVersion === t.version)) {
            setSavedId(d.docId);
            savedIdRef.current = d.docId;
            updatedAt.current = d.updatedAt;
            if (d.pending === false) {
              lastSaved.current = snapshot(withDefaults(t, d.data as Data), d.edits as Edits, d.title ?? t.title);
            }
          } else if (d.templateVersion && d.templateVersion !== t.version) {
            blocked.current = true;
            setDraftVersionMismatch(d.templateVersion);
            setAutosaved("conflict");
          }
          if (d.title) setTitle(d.title);
        }
      }
      if (!cancelled) setReady(true);
    })();
    return () => {
      cancelled = true;
    };
  // The initial snapshot belongs to this editor instance. Signing in may
  // enable account autosave, but must not reload over the current form.
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [t, docId, authLoading]);

  // After a sign-out (here or in another tab) the draft is not written back.
  const signedOut = useRef(false);
  const [cleared, setCleared] = useState(false);
  useEffect(() => onDraftsCleared(() => {
    generation.current++;
    signedOut.current = true;
    setCleared(true);
  }), []);
  useEffect(() => onSignOut(() => (signedOut.current = true)), []);

  // Autosave the draft locally on every change. Not debounced: leaving the
  // page right after typing (e.g. to sign in) must not lose the last edits.
  const saveLocally = useCallback(() => {
    if (!ready || loadError || signedOut.current || draftVersionMismatch) return;
    const id = savedIdRef.current ?? undefined;
    const draft = {
      data, edits, docId: id, title,
      updatedAt: updatedAt.current, templateVersion: t.version,
      pending: blocked.current || snapshot(data, edits, title) !== lastSaved.current,
    };
    if (id && !draft.pending) {
      setLocalSaved(null);
      return;
    }
    const saved = saveDraft(docId ? documentDraftKey(t.slug, docId) : t.slug, draft);
    if (!docId && id) {
      // Saving the first time opens the dedicated document URL next.
      setLocalSaved(saveDraft(documentDraftKey(t.slug, id), draft) && saved);
    } else {
      setLocalSaved(saved);
    }
  }, [data, edits, title, docId, ready, loadError, draftVersionMismatch, t.slug, t.version]);
  useEffect(saveLocally, [saveLocally, savedId, autosaved]);

  // Writes to the account one request at a time (a create must finish before
  // the next change patches it). draft: undefined is an autosave (a new
  // document is created as a draft, an existing one keeps its mark); false is
  // «Сохранить» or a download.
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const persist = useCallback(
    (body: { title: string; data: Data; edits: Edits }, draft?: false, copy = false): Promise<string> => {
      const currentGeneration = generation.current;
      const run = async () => {
        if (generation.current !== currentGeneration) throw new DOMException("Форма очищена", "AbortError");
        if (signedOut.current) throw new Error("Сеанс завершён");
        if (draftVersionMismatch) throw new Error("Сначала откройте прежнюю версию шаблона");
        if (blocked.current && !copy) throw new Error("Сохраните правки отдельной копией");
        const id = savedIdRef.current;
        const r = id && !copy
          ? await api<{ document: SavedDoc }>(`/documents/${id}`, { method: "PATCH", json: { ...body, updatedAt: updatedAt.current, draft } })
          : await api<{ document: SavedDoc }>("/documents", { method: "POST", json: { templateSlug: t.slug, templateVersion: t.version, ...body, ...(copy ? { copy: true } : fromAI ? { fromAI: true } : {}), ...(draft === undefined ? { draft: true } : {}) } });
        if (generation.current !== currentGeneration || signedOut.current) throw new DOMException("Форма закрыта", "AbortError");
        // A slow response must not erase a newer edit, including another tab's.
        const keys = [documentDraftKey(t.slug, docId ?? r.document.id), t.slug];
        for (const key of keys) {
          const local = loadDraft(key);
          if (!local || local.docId !== (id ?? undefined) || local.templateVersion !== t.version) continue;
          if (snapshot(local.data as Data, local.edits as Edits, local.title ?? t.title) === snapshot(body.data, body.edits, body.title)) {
            try { localStorage.removeItem(draftKey(key)); } catch { /* blocked */ }
          }
        }
        savedIdRef.current = r.document.id;
        updatedAt.current = r.document.updatedAt;
        blocked.current = false;
        setSavedId(r.document.id);
        return r.document.id;
      };
      const p = chain.current.then(run, run);
      chain.current = p.catch(() => {});
      return p;
    },
    [fromAI, t.slug, t.version, t.title, docId, draftVersionMismatch],
  );

  const reportSaveError = useCallback((error: unknown) => {
    if (error instanceof DOMException && error.name === "AbortError") return;
    if (error instanceof ApiError && (error.code === "document_conflict" || error.status === 404)) {
      blocked.current = true;
    }
    setAutosaved(blocked.current ? "conflict" : "error");
  }, []);

  useEffect(() => {
    if (autosaved !== "error") return;
    const retry = () => setSaveTry((n) => n + 1);
    window.addEventListener("online", retry);
    return () => window.removeEventListener("online", retry);
  }, [autosaved]);

  // Signed in: a change is saved to the account after a pause in typing.
  // The address keeps no ?doc= for it (the page remounts on a new id); the
  // browser draft remembers the id, and the account lists the draft.
  useEffect(() => {
    if (!ready || loadError || !autosave || signedOut.current || blocked.current) return;
    const snap = snapshot(data, edits, title);
    if (snap === lastSaved.current) return;
    const h = setTimeout(async () => {
      if (signedOut.current) return;
      setAutosaved("saving");
      try {
        await persist({ title, data, edits });
        lastSaved.current = snap;
        setAutosaved("saved");
      } catch (error) {
        reportSaveError(error);
      }
    }, autosaveMs);
    return () => clearTimeout(h);
  }, [data, edits, title, ready, loadError, autosave, autosaveMs, persist, saveTry, reportSaveError]);

  // Live preview (debounced, latest response wins). A request the next
  // change made stale is aborted, so the server stops working on it.
  useEffect(() => {
    if (!ready) return;
    const my = ++seq.current;
    const ctl = new AbortController();
    const h = setTimeout(async () => {
      try {
        const r = await api<{ document: RenderedDoc; errors: Record<string, string>; missing?: string[] }>(`/templates/${t.slug}/preview?version=${t.version}`, {
          method: "POST",
          json: { data, edits },
          signal: ctl.signal,
        });
        if (my === seq.current) {
          setDoc(r.document);
          setErrors(r.errors ?? {});
          setMissing(r.missing ?? []);
          setPreviewFailed(false);
        }
      } catch {
        // Keep the last preview; an aborted (stale) request is not a failure.
        if (!ctl.signal.aborted && my === seq.current) setPreviewFailed(true);
      }
    }, doc ? 220 : 0);
    return () => {
      clearTimeout(h);
      ctl.abort();
    };
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [data, edits, ready, t.slug, t.version, previewTry]);

  const retryPreview = useCallback(() => setPreviewTry((n) => n + 1), []);

  const setField = useCallback((id: string, v: unknown) => setData((d) => ({ ...d, [id]: v })), []);

  const save = useCallback(async (copy = false): Promise<string> => {
    try {
      const id = await persist({ title, data, edits }, false, copy);
      lastSaved.current = snapshot(data, edits, title);
      setAutosaved("saved");
      return id;
    } catch (error) {
      reportSaveError(error);
      throw error;
    }
  }, [persist, title, data, edits, reportSaveError]);

  const reset = useCallback(() => {
    generation.current++;
    setData(withDefaults(t, {}));
    setEdits({});
    setSavedId(null);
    savedIdRef.current = null;
    updatedAt.current = undefined;
    blocked.current = false;
    setDraftVersionMismatch(undefined);
    setAutosaved("idle");
    lastSaved.current = snapshot(withDefaults(t, {}), {}, t.title);
    setTitle(t.title);
    try {
      localStorage.removeItem(draftKey(t.slug));
      if (docId) localStorage.removeItem(draftKey(documentDraftKey(t.slug, docId)));
    } catch {
      /* ignore */
    }
  }, [t, docId]);

  return { cleared, data, setData, setField, edits, setEdits, doc, errors, missing, ready, loadError, previewFailed, retryPreview, savedId, title, setTitle, save, reset, autosaved, localSaved, draftVersionMismatch, saveLocally, retryAutosave: () => setSaveTry((n) => n + 1), savedRevision: () => updatedAt.current };
}
