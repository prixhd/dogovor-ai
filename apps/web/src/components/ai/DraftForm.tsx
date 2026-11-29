"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { FilePlus2, Sparkles } from "lucide-react";
import { Button, LinkButton } from "@/components/ui/Button";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";

const examples = ["Договор хранения велосипеда на 3 месяца", "Расписка о получении денег за машину", "Договор подряда на ремонт квартиры"];

/** «Составить документ»: AI drafts a document from a description (signed-in users). */
export function DraftForm({ initial }: { initial: string }) {
  const { user, loading } = useAuth();
  const router = useRouter();
  const [text, setText] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  // The catalog search text arrives as ?q=: fill it once and clean the URL.
  useEffect(() => {
    if (initial) window.history.replaceState(null, "", window.location.pathname + "?mode=draft");
  }, [initial]);

  if (loading) return null;
  if (!user) {
    // Keep the description through sign-in.
    const next = encodeURIComponent(`/ai?mode=draft${text.trim() ? `&q=${encodeURIComponent(text.trim().slice(0, 1000))}` : ""}`);
    return (
      <div className="flex flex-col items-start gap-4 rounded-3xl border border-line bg-surface p-6 shadow-soft" data-testid="draft-login">
        <span className="grid size-11 place-items-center rounded-2xl bg-ai-soft text-ai-strong"><FilePlus2 className="size-5" /></span>
        <h2 className="font-display text-xl font-bold">Составление документа доступно после входа</h2>
        <p className="text-text-2">ИИ составит документ по вашему описанию и сохранит его в кабинете: там его можно доработать и скачать в DOCX.</p>
        <div className="flex flex-wrap gap-2">
          <LinkButton href={`/login?next=${next}`}>Войти</LinkButton>
          <LinkButton href={`/register?next=${next}`} variant="secondary">Создать аккаунт</LinkButton>
        </div>
      </div>
    );
  }

  const submit = async (value: string) => {
    const description = value.trim();
    if (!description || busy) return;
    setBusy(true);
    setError("");
    try {
      const r = await api<{ document: { id: string } }>("/ai/draft", { method: "POST", json: { description } });
      router.push(`/d/${r.document.id}`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "ИИ сейчас недоступен. Попробуйте позже");
      setBusy(false);
    }
  };

  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        submit(text);
      }}
      className="flex flex-col gap-4 rounded-3xl border border-line bg-surface p-5 shadow-soft sm:p-6"
    >
      <div className="flex flex-col gap-2">
        <label htmlFor="draft-text" className="font-display text-lg font-bold">Опишите документ</label>
        <p id="draft-note" className="text-sm text-text-2">Кто стороны, что передаётся или делается, сроки и деньги. ИИ составит черновик по российскому праву и сохранит его в кабинете. Юрист его не проверял.</p>
      </div>
      <textarea
        id="draft-text"
        aria-describedby="draft-note"
        value={text}
        onChange={(e) => setText(e.target.value)}
        rows={5}
        maxLength={1000}
        placeholder="Например: договор хранения велосипеда в моём гараже на 3 месяца за 3000 рублей"
        className="resize-y rounded-2xl border border-line bg-bg px-4 py-3 text-[15px] outline-none placeholder:text-text-2 focus:border-ai focus:ring-4 focus:ring-ai/15"
      />
      <ul className="flex flex-wrap gap-2" aria-label="Примеры">
        {examples.map((x) => (
          <li key={x}>
            <button type="button" onClick={() => setText(x)} className="rounded-full border border-line px-3 py-1.5 text-[13px] text-text-2 transition-colors hover:border-ai/50 hover:text-text">{x}</button>
          </li>
        ))}
      </ul>
      {error && <p role="alert" className="rounded-xl bg-[#fde3df] px-3 py-2 text-sm text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]">{error}</p>}
      <div className="flex flex-wrap items-center gap-3">
        <Button type="submit" variant="ai" loading={busy} disabled={!text.trim()}><Sparkles className="size-4" />{busy ? "Составляю документ…" : "Составить документ"}</Button>
        <span className="text-xs text-text-2">Стоит 1 вопрос из дневного лимита</span>
      </div>
    </form>
  );
}
