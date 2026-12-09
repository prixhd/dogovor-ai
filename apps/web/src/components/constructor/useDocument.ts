"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "@/lib/api";
import type { Data, Edits, RenderedDoc, Template } from "@/lib/template";
import { withDefaults } from "@/lib/template";
import { draftKey, loadDraft, onSignOut, saveDraft } from "@/lib/drafts";

export type SavedDoc = { id: string; title: string; templateSlug: string; templateVersion: number; data: Data; edits: Edits; updatedAt: string; draft?: boolean };

/** State of the autosave to the account, for the toolbar. */
export type AutosaveState = "idle" | "saving" | "saved" | "error";

type Options = {
  /** Signed in: changes are saved to the account (owner, 09.12). */
  autosave?: boolean;
  /** Pause after the last change before saving. */
  autosaveMs?: number;
};

const snapshot = (data: Data, edits: Edits, title: string) => JSON.stringify({ data, edits, title });

const isNotFound = (e: unknown) => e instanceof Error && "status" in e && (e as { status: number }).status === 404;

/**
 * Holds questionnaire data + accepted edits, autosaves the draft in the
 * browser (and, signed in, to the account as a draft document) and keeps a
 * debounced server-rendered preview in sync.
 */
export function useDocument(t: Template, docId: string | null, { autosave = false, autosaveMs = 1500 }: Options = {}) {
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
  const savedIdRef = useRef<string | null>(docId);
  // What the account holds: an unchanged form is not saved. Without a saved
  // document that is the empty form, so a browser draft (typed before signing
  // in) moves to the account.
  const lastSaved = useRef(snapshot(withDefaults(t, {}), {}, t.title));

  // Initial load: saved document (by id) or the browser draft.
  useEffect(() => {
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
          setData(withDefaults(t, r.document.data));
          setEdits(r.document.edits ?? {});
          setTitle(r.document.title);
          setSavedId(r.document.id);
          savedIdRef.current = r.document.id;
          lastSaved.current = snapshot(withDefaults(t, r.document.data), r.document.edits ?? {}, r.document.title);
        } catch (e) {
          setLoadError(e instanceof Error ? e.message : "Не удалось открыть документ");
        }
      } else {
        // A new form: autosave must not patch the document opened before.
        savedIdRef.current = null;
        lastSaved.current = snapshot(withDefaults(t, {}), {}, t.title);
        const d = loadDraft(t.slug);
        if (d) {
          setData(withDefaults(t, d.data as Data));
          setEdits((d.edits as Edits) ?? {});
          if (d.docId) {
            setSavedId(d.docId);
            savedIdRef.current = d.docId;
          }
          if (d.title) setTitle(d.title);
        }
      }
      if (!cancelled) setReady(true);
    })();
    return () => {
      cancelled = true;
    };
  }, [t, docId]);

  // After a sign-out (here or in another tab) the draft is not written back.
  const signedOut = useRef(false);
  useEffect(() => onSignOut(() => (signedOut.current = true)), []);

  // Autosave the draft locally on every change. Not debounced: leaving the
  // page right after typing (e.g. to sign in) must not lose the last edits.
  useEffect(() => {
    if (!ready || signedOut.current) return;
    saveDraft(t.slug, { data, edits, docId: savedId ?? undefined, title });
  }, [data, edits, savedId, title, ready, t.slug]);

  // Writes to the account one request at a time (a create must finish before
  // the next change patches it). draft: undefined is an autosave (a new
  // document is created as a draft, an existing one keeps its mark); false is
  // «Сохранить» or a download.
  const chain = useRef<Promise<unknown>>(Promise.resolve());
  const persist = useCallback(
    (body: { title: string; data: Data; edits: Edits }, draft?: false): Promise<string> => {
      const run = async () => {
        const id = savedIdRef.current;
        if (id) {
          try {
            await api(`/documents/${id}`, { method: "PATCH", json: draft === undefined ? body : { ...body, draft } });
            return id;
          } catch (e) {
            // The saved document may belong to another account or be deleted.
            if (!isNotFound(e)) throw e;
          }
        }
        const r = await api<{ document: SavedDoc }>("/documents", { method: "POST", json: { templateSlug: t.slug, ...body, ...(draft === undefined ? { draft: true } : {}) } });
        savedIdRef.current = r.document.id;
        setSavedId(r.document.id);
        return r.document.id;
      };
      const p = chain.current.then(run, run);
      chain.current = p.catch(() => {});
      return p;
    },
    [t.slug],
  );

  // Signed in: a change is saved to the account after a pause in typing.
  // The address keeps no ?doc= for it (the page remounts on a new id); the
  // browser draft remembers the id, and the account lists the draft.
  useEffect(() => {
    if (!ready || !autosave || signedOut.current) return;
    const snap = snapshot(data, edits, title);
    if (snap === lastSaved.current) return;
    const h = setTimeout(async () => {
      setAutosaved("saving");
      try {
        await persist({ title, data, edits });
        lastSaved.current = snap;
        setAutosaved("saved");
      } catch {
        setAutosaved("error");
      }
    }, autosaveMs);
    return () => clearTimeout(h);
  }, [data, edits, title, ready, autosave, autosaveMs, persist]);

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
  }, [data, edits, ready, t.slug, previewTry]);

  const retryPreview = useCallback(() => setPreviewTry((n) => n + 1), []);

  const setField = useCallback((id: string, v: unknown) => setData((d) => ({ ...d, [id]: v })), []);

  const save = useCallback(async (): Promise<string> => {
    const id = await persist({ title, data, edits }, false);
    lastSaved.current = snapshot(data, edits, title);
    setAutosaved("saved");
    return id;
  }, [persist, title, data, edits]);

  const reset = useCallback(() => {
    setData(withDefaults(t, {}));
    setEdits({});
    setSavedId(null);
    savedIdRef.current = null;
    lastSaved.current = snapshot(withDefaults(t, {}), {}, t.title);
    setTitle(t.title);
    try {
      localStorage.removeItem(draftKey(t.slug));
    } catch {
      /* ignore */
    }
  }, [t]);

  return { data, setData, setField, edits, setEdits, doc, errors, missing, ready, loadError, previewFailed, retryPreview, savedId, title, setTitle, save, reset, autosaved };
}
