"use client";

import { useEffect, useRef, useState } from "react";
import { usePathname } from "next/navigation";
import { ArrowLeft, LifeBuoy, X } from "lucide-react";
import { LawyerThread } from "@/components/lawyer/LawyerThread";
import { Button, LinkButton } from "@/components/ui/Button";
import { useCaptcha } from "@/components/ui/Captcha";
import { CopyBlock } from "@/components/ui/CopyBlock";
import { useAuth } from "@/lib/auth";
import type { Contact } from "@/lib/siteInfo";
import { GuestErase } from "./GuestErase";
import { categories, clipMessage, createSupportRequest, guestEmailOk, messageError, sentAddress, widgetStep, type Topic } from "@/lib/support";
import type { OpenOptions } from "./SupportProvider";

const field = "rounded-xl border border-line bg-bg px-3 py-2 text-sm outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10";

/** The help widget: a topic, one filter question, then the question itself.
 *  Guests write to support with an email; the lawyer needs an account. */
export function SupportWidget({ start, contacts, onClose }: { start: OpenOptions; contacts: Contact[]; onClose: () => void }) {
  const { user, loading } = useAuth();
  const path = usePathname();
  const [topic, setTopic] = useState<Topic | "contacts" | null>(start.topic ?? null);
  const [category, setCategory] = useState<string | null>(start.category ?? null);
  const [message, setMessage] = useState("");
  const [erase, setErase] = useState(false);
  const [email, setEmail] = useState("");
  const [website, setWebsite] = useState(""); // honeypot
  const [sentTo, setSentTo] = useState<string | null>(null);
  const [requestId, setRequestId] = useState<string | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const box = useRef<HTMLDivElement>(null);

  const step = widgetStep({ topic, category, signedIn: !!user, authLoading: loading, requestId, sentTo });
  const captcha = useCaptcha(!user && step === "compose"); // guests only; off without server keys
  // The clicked step button leaves the page: keep the focus in the widget so
  // the keyboard (and Escape) still works.
  useEffect(() => {
    box.current?.focus();
  }, [step]);

  const back = () => {
    setError("");
    if (step === "category" || step === "contacts") setTopic(null);
    else setCategory(null);
  };

  const send = async () => {
    if (topic !== "lawyer" && topic !== "support") return;
    const bad = messageError(message);
    if (bad) return setError(bad);
    if (!user && !guestEmailOk(email)) return setError("Укажите почту для ответа");
    setBusy(true);
    setError("");
    try {
      const r = await createSupportRequest({ topic, category: category ?? "other", message: message.trim(), email: user ? undefined : email.trim(), website, captchaToken: user ? undefined : captcha.token || undefined });
      if (r.request) setRequestId(r.request.id);
      // No request back (a user caught by the trap field): the answer still
      // names the address the reply would go to.
      else setSentTo(sentAddress(user?.email ?? null, email));
    } catch (e) {
      captcha.reset();
      setError(e instanceof Error ? e.message : "Не удалось отправить");
    } finally {
      setBusy(false);
    }
  };

  const title = topic === "lawyer" ? "Вопрос юристу" : topic === "support" ? "Поддержка" : topic === "contacts" ? "Контакты" : "Помощь";

  return (
    <div
      ref={box}
      tabIndex={-1}
      role="dialog"
      aria-label="Помощь"
      onKeyDown={(e) => e.key === "Escape" && onClose()}
      className="fixed inset-x-2 bottom-[calc(0.5rem+var(--cookie-notice-h,0px))] z-50 flex max-h-[calc(85vh-var(--cookie-notice-h,0px))] flex-col gap-3 overflow-y-auto rounded-3xl border border-line bg-surface p-4 shadow-lift outline-none sm:inset-x-auto sm:bottom-[calc(1rem+var(--cookie-notice-h,0px))] sm:right-4 sm:w-[380px] print:hidden"
    >
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-1">
          {(step === "category" || step === "wait" || step === "login" || step === "compose" || step === "contacts") && (
            <button type="button" onClick={back} aria-label="Назад" className="grid size-8 place-items-center rounded-full hover:bg-surface-2">
              <ArrowLeft className="size-4" />
            </button>
          )}
          <p className="flex items-center gap-2 font-display font-bold"><LifeBuoy className="size-4 text-accent" aria-hidden />{title}</p>
        </div>
        <button type="button" onClick={onClose} aria-label="Закрыть помощь" className="grid size-8 place-items-center rounded-full hover:bg-surface-2">
          <X className="size-4" />
        </button>
      </div>

      {step === "topic" && (
        <>
          <p className="text-sm">С чем помочь?</p>
          <div className="flex flex-col gap-2">
            <Button variant="secondary" onClick={() => setTopic("lawyer")}>Вопрос юристу</Button>
            <Button variant="secondary" onClick={() => setTopic("support")}>Проблема с сайтом</Button>
            <Button variant="secondary" onClick={() => setTopic("contacts")}>Контакты</Button>
            <button type="button" className="text-sm text-text-2" aria-expanded={erase} onClick={() => setErase(!erase)}>Удалить гостевые обращения</button>
            {erase && <GuestErase />}
          </div>
        </>
      )}

      {step === "category" && (topic === "lawyer" || topic === "support") && (
        <>
          <p className="text-sm">{topic === "lawyer" ? "Что нужно?" : "Что случилось?"}</p>
          <div className="flex flex-col gap-2">
            {categories[topic].map((c) => (
              <Button key={c.id} variant="secondary" onClick={() => setCategory(c.id)}>{c.label}</Button>
            ))}
          </div>
        </>
      )}

      {step === "wait" && <p className="text-sm text-text-2" role="status">Загрузка…</p>}
      {step === "login" && (
        <>
          <p className="text-sm">Войдите, чтобы написать юристу: ответ придёт в кабинет и на почту.</p>
          <LinkButton href={`/login?next=${encodeURIComponent(path || "/")}`} size="sm" className="self-start">Войти</LinkButton>
        </>
      )}

      {step === "compose" && (
        <>
          <label className="flex flex-col gap-1.5 text-sm">
            Опишите вопрос
            <textarea value={message} onChange={(e) => setMessage(clipMessage(e.target.value))} rows={4} className={`resize-none ${field}`} />
          </label>
          {!user && (
            <label className="flex flex-col gap-1.5 text-sm">
              Почта для ответа
              <input type="email" value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="email" spellCheck={false} className={field} />
              <span className="text-caption text-text-2">Ответ придёт на эту почту.</span>
            </label>
          )}
          {!user && captcha.widget}
          {/* Hidden from people; bots fill it in. */}
          <label aria-hidden className="absolute -left-[9999px] h-px w-px overflow-hidden">
            Сайт
            <input tabIndex={-1} autoComplete="off" value={website} onChange={(e) => setWebsite(e.target.value)} />
          </label>
          <Button size="sm" onClick={send} loading={busy} className="self-start">Отправить</Button>
        </>
      )}

      {step === "sent" && <p className="rounded-2xl bg-tag-green px-3 py-2 text-sm text-tag-green-fg">Отправлено. Ответ придёт на {sentTo}</p>}

      {step === "thread" && requestId && (
        <>
          <p className="rounded-2xl bg-tag-green px-3 py-2 text-caption text-tag-green-fg">Отправлено. Ответ появится здесь и в кабинете, а на почту придёт письмо.</p>
          <LawyerThread requestId={requestId} className="h-[45vh] sm:h-[320px]" />
        </>
      )}

      {step === "contacts" && (
        <>
          <div className="flex flex-col gap-2">
            {contacts.map((c) => <CopyBlock key={c.label} label={c.label} value={c.value} compact />)}
          </div>
          <p className="text-sm text-text-2">{contacts.length ? "Напишите или позвоните сами. Нажмите на контакт, чтобы скопировать." : "Напишите или позвоните сами: контакты скоро появятся здесь."}</p>
        </>
      )}

      {error && <p role="alert" className="text-caption text-danger">{error}</p>}
    </div>
  );
}
