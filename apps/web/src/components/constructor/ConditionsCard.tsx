"use client";

import { useState } from "react";
import { ListPlus, Sparkles } from "lucide-react";
import { Button } from "@/components/ui/Button";

const MAX = 400;

/** The instruction the AI editor gets for the person's own conditions. */
export function conditionsInstruction(text: string): string {
  return `Учти мои условия и впиши их в подходящие пункты договора, ничего не придумывая сверх них: ${text.trim().slice(0, MAX)}`;
}

/**
 * «Ваши условия» (client's edits of 02.12): the person writes the terms they
 * need in their own words (prepayment, deliveries in parts, a deadline); the
 * AI editor turns them into edits of the right clauses, which the person
 * accepts or rejects one by one, as with any AI edit.
 */
export function ConditionsCard({ onSubmit, busy }: { onSubmit: (instruction: string) => void; busy?: boolean }) {
  const [text, setText] = useState("");
  return (
    <section aria-labelledby="conditions-title" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-5" data-testid="conditions">
      <h2 id="conditions-title" className="flex items-center gap-2 font-display text-base font-bold">
        <ListPlus className="size-4 text-accent" aria-hidden />Ваши условия
      </h2>
      <label htmlFor="conditions-text" className="text-sm text-text-2">
        Что важно учесть в договоре: предоплата, сроки, порядок поставки, особые требования.
      </label>
      <textarea
        id="conditions-text"
        value={text}
        onChange={(e) => setText(e.target.value)}
        maxLength={MAX}
        rows={3}
        placeholder="Например: предоплата 30%, остаток в течение 5 дней после поставки"
        className="resize-none rounded-xl border border-line bg-bg px-3.5 py-2.5 text-[15px] outline-none [field-sizing:content] placeholder:text-text-2/80 focus:border-ai focus:ring-4 focus:ring-ai/15"
      />
      <Button type="button" variant="ai" size="sm" loading={busy} disabled={!text.trim()} onClick={() => onSubmit(conditionsInstruction(text))} className="self-start">
        <Sparkles className="size-4" aria-hidden />Учесть в договоре
      </Button>
      <p className="text-xs text-text-2">ИИ предложит правки в нужных пунктах, вы примете или отклоните каждую.</p>
    </section>
  );
}
