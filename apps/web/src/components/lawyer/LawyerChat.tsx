"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { Scale, X } from "lucide-react";
import { Button, LinkButton } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { ApiError } from "@/lib/api";
import { checkRequest, createRequest, nextStep, openRequestFor, OpenExistsError, type Missing } from "@/lib/lawyer";
import type { Data, Edits } from "@/lib/template";
import { LawyerThread } from "./LawyerThread";

// The saved document was deleted (in another tab): the server answers
// bad_document. It is not sent as an unsaved one (the server would read it
// against the published template version, not the document's own): the
// person saves it again, and the new id works.
const docDeleted = (e: unknown) => e instanceof ApiError && e.code === "bad_document";
const docDeletedMsg = "Сохранённый документ удалён в другой вкладке. Сохраните документ ещё раз и отправьте снова.";

type Props = {
  open: boolean;
  onClose: () => void;
  slug: string;
  title: string;
  data: Data;
  edits: Edits;
  /** The saved document, if any: its open request opens straight away. */
  docId: string | null;
  signedIn: boolean;
  loginHref: string;
  /** «Заполнить до конца»: take the user to the first empty field. */
  onFillField: (id: string) => void;
};

/** «Наш юрист»: a small window at the bottom right of the constructor. */
export function LawyerChat({ open, onClose, slug, title, data, edits, docId, signedIn, loginHref, onFillField }: Props) {
  const [asked, setAsked] = useState(false);
  const [missing, setMissing] = useState<Missing[] | null>(null);
  const [partialOk, setPartialOk] = useState(false);
  const [requestId, setRequestId] = useState<string | null>(null);
  const [justSent, setJustSent] = useState(false);
  const [message, setMessage] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [note, setNote] = useState("");
  const [goneDoc, setGoneDoc] = useState<string | null>(null);
  const goneIds = useRef(new Set<string>());
  const box = useRef<HTMLDivElement>(null);
  const docIsGone = !!docId && docId === goneDoc;
  const doc = docIsGone ? null : docId;

  // A saved document with an open request shows the conversation at once.
  useEffect(() => {
    if (!open || !signedIn || !doc || requestId) return;
    let cancelled = false;
    openRequestFor(doc)
      .then((id) => !cancelled && id && !goneIds.current.has(id) && setRequestId(id))
      .catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [open, signedIn, doc, requestId]);

  // The request was deleted in another tab: back to the start.
  const gone = useCallback(() => {
    if (requestId) goneIds.current.add(requestId);
    setRequestId(null);
    setAsked(false);
    setMissing(null);
    setPartialOk(false);
    setJustSent(false);
    setNote("Обращение удалено. Можно задать новый вопрос.");
  }, [requestId]);

  useEffect(() => {
    if (open) box.current?.focus();
  }, [open]);

  if (!open) return null;

  const step = asked || requestId ? nextStep({ signedIn, missing, partialOk, requestId }) : "ask";

  const yes = async () => {
    setAsked(true);
    setError("");
    setNote("");
    if (!signedIn) return;
    if (docIsGone) return setError(docDeletedMsg);
    setBusy(true);
    try {
      setMissing(await checkRequest(slug, data, doc));
    } catch (e) {
      if (doc && docDeleted(e)) {
        setGoneDoc(doc);
        return setError(docDeletedMsg);
      }
      setError(e instanceof Error ? e.message : "Не удалось проверить документ");
    } finally {
      setBusy(false);
    }
  };

  const fill = () => {
    const first = missing?.[0];
    setAsked(false);
    setMissing(null);
    onClose();
    if (first) onFillField(first.id);
  };

  const send = async () => {
    setBusy(true);
    setError("");
    try {
      const r = await createRequest({ templateSlug: slug, documentId: doc, data, edits, title, message: message.trim() || undefined, partial: partialOk });
      setRequestId(r.id);
      setJustSent(true);
      setMessage("");
    } catch (e) {
      if (e instanceof OpenExistsError) setRequestId(e.id);
      else if (doc && docDeleted(e)) {
        setGoneDoc(doc);
        setAsked(false);
        setMissing(null);
        setError(docDeletedMsg);
      } else setError(e instanceof Error ? e.message : "Не удалось отправить");
    } finally {
      setBusy(false);
    }
  };

  return (
    <div
      ref={box}
      tabIndex={-1}
      role="dialog"
      aria-label="Наш юрист"
      onKeyDown={(e) => e.key === "Escape" && onClose()}
      className="fixed inset-x-2 bottom-[calc(0.5rem+var(--cookie-notice-h,0px))] z-40 flex max-h-[calc(80vh-var(--cookie-notice-h,0px))] flex-col gap-3 rounded-3xl border border-line bg-surface p-4 shadow-lift outline-none sm:inset-x-auto sm:bottom-[calc(1rem+var(--cookie-notice-h,0px))] sm:right-4 sm:w-[380px] print:hidden"
    >
      <div className="flex items-center justify-between">
        <p className="flex items-center gap-2 font-display font-bold"><Scale className="size-4 text-accent" />Наш юрист</p>
        <button type="button" onClick={onClose} aria-label="Закрыть окно юриста" className="grid size-8 place-items-center rounded-full hover:bg-surface-2">
          <X className="size-4" />
        </button>
      </div>

      {step === "ask" && (
        <>
          {note && <p className="rounded-2xl bg-surface-2 px-3 py-2 text-caption text-text-2">{note}</p>}
          <p className="text-sm">Нужна консультация юриста по документу «{title}»?</p>
          <div className="flex gap-2">
            <Button size="sm" onClick={yes} loading={busy}>Да</Button>
            <Button size="sm" variant="secondary" onClick={onClose}>Нет</Button>
          </div>
        </>
      )}

      {step === "login" && (
        <>
          <p className="text-sm">Войдите, чтобы написать юристу. Анкета сохранена в браузере и никуда не пропадёт.</p>
          <LinkButton href={loginHref} size="sm" className="self-start">Войти</LinkButton>
        </>
      )}

      {step === "compose" && (
        <>
          <label className="flex flex-col gap-1.5 text-sm">
            Что хотите спросить? (необязательно)
            <textarea
              value={message}
              onChange={(e) => setMessage(e.target.value.slice(0, 2000))}
              rows={3}
              className="resize-none rounded-xl border border-line bg-bg px-3 py-2 outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10"
            />
          </label>
          <p className="text-caption text-text-2">Юрист увидит документ со всеми данными, которые вы ввели.</p>
          <Button size="sm" onClick={send} loading={busy} className="self-start">Отправить юристу</Button>
        </>
      )}

      {step === "thread" && requestId && (
        <>
          {justSent && <p className="rounded-2xl bg-tag-green px-3 py-2 text-caption text-tag-green-fg">Отправлено. Юрист ответит здесь и пришлёт письмо на почту.</p>}
          <LawyerThread requestId={requestId} onGone={gone} className="h-[50vh] sm:h-[360px]" />
        </>
      )}

      {error && <p role="alert" className="text-caption text-danger">{error}</p>}

      {/* The native dialog calls onClose on programmatic close too: after
          «Отправить как есть» (partialOk) the window must stay on compose. */}
      <Modal open={step === "incomplete"} onClose={() => !partialOk && setAsked(false)} title="Документ заполнен не полностью">
        <div className="flex flex-col gap-4">
          <p className="text-text-2">Не заполнены обязательные поля:</p>
          <ul className="list-disc pl-5 text-sm">
            {(missing ?? []).slice(0, 8).map((m) => <li key={m.id}>{m.label}</li>)}
            {(missing?.length ?? 0) > 8 && <li>и ещё {(missing?.length ?? 0) - 8}</li>}
          </ul>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Button onClick={fill} className="flex-1">Заполнить до конца</Button>
            <Button variant="secondary" onClick={() => setPartialOk(true)} className="flex-1">Отправить как есть</Button>
          </div>
        </div>
      </Modal>
    </div>
  );
}
