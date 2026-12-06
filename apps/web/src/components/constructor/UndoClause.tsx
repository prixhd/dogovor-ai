"use client";

import { useEffect, useRef, useState } from "react";
import { RotateCcw } from "lucide-react";

/**
 * «Убрать пункт» / «Вернуть исходный текст» under a clause the person or
 * the AI changed. It asks on the spot first (the change is lost otherwise),
 * and the parent moves the focus into the document once it is done.
 */
export function UndoClause({ inserted, num, onConfirm }: { inserted: boolean; num?: string; onConfirm: () => void }) {
  const [asking, setAsking] = useState(false);
  // done: «Да» was pressed. The document re-renders a moment later (its
  // render waits ~220 ms), so the question goes away now.
  const [done, setDone] = useState(false);
  const no = useRef<HTMLButtonElement>(null);
  const main = useRef<HTMLButtonElement>(null);
  const asked = useRef(false);
  // The focus follows the question: to «Нет» when it opens, back to the
  // button when the person says no.
  useEffect(() => {
    if (asking) no.current?.focus();
    else if (asked.current) main.current?.focus();
    asked.current = asking;
  }, [asking]);
  const label = inserted ? "Убрать пункт" : "Вернуть исходный текст";
  const n = num ? " " + num.replace(/\.$/, "") : "";
  const link = "text-xs font-medium underline-offset-4 hover:underline";

  if (done) return null;
  if (!asking) {
    return (
      <button ref={main} type="button" onClick={() => setAsking(true)} aria-label={`${inserted ? "Убрать пункт" : "Вернуть исходный текст пункта"}${n}`} className={`mt-1 flex items-center gap-1 text-text-2 hover:text-text print:hidden ${link}`}>
        <RotateCcw className="size-3" aria-hidden />
        {label}
      </button>
    );
  }
  return (
    <span role="group" aria-label={label} className="mt-1 flex items-center gap-3 text-xs print:hidden">
      <span className="text-text-2">{inserted ? "Убрать пункт?" : "Вернуть текст шаблона?"}</span>
      <button type="button" onClick={() => { setDone(true); onConfirm(); }} className={`text-danger ${link}`}>Да</button>
      <button ref={no} type="button" onClick={() => setAsking(false)} className={`text-text-2 hover:text-text ${link}`}>Нет</button>
    </span>
  );
}
