"use client";

import { useRef, useState } from "react";
import { Check, RotateCcw, X } from "lucide-react";

type State = "pending" | "accepted" | "rejected";

const button =
  "inline-flex min-h-11 items-center justify-center gap-2 rounded-full px-5 text-caption font-medium focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-on-ink";
const filled = `${button} bg-on-ink text-ink-block hover:bg-on-ink/85`;
const outline = `${button} border border-on-ink/25 hover:bg-on-ink/10`;

/**
 * A small honest demo of how the assistant proposes an edit: the user really
 * accepts or rejects it, and can replay it. Local state only, nothing is sent.
 * Sits on the always-dark AI block, so it uses on-ink tokens.
 */
export function EditDemo() {
  const [state, setState] = useState<State>("pending");
  const acceptRef = useRef<HTMLButtonElement>(null);

  function replay() {
    setState("pending");
    // The «Принять» button is rendered again only after the state change.
    requestAnimationFrame(() => acceptRef.current?.focus());
  }

  return (
    <figure aria-label="Пример правки ИИ: было и стало" className="rounded-3xl border border-on-ink/15 bg-on-ink/[0.04] p-6 sm:p-8">
      <figcaption className="text-caption text-on-ink/60">Попробуйте: так ИИ предлагает правку в конструкторе</figcaption>
      <p className="mt-5 font-serif text-lg leading-relaxed">
        Работнику устанавливается испытание сроком{" "}
        {state === "pending" && (
          <>
            <del className="text-on-ink/45 decoration-on-ink/45">6 месяцев</del>{" "}
            <ins className="rounded box-decoration-clone bg-ai/25 px-1 no-underline">3 месяца</ins>
          </>
        )}
        {state === "accepted" && <span className="rounded bg-ai/25 px-1">3 месяца</span>}
        {state === "rejected" && "6 месяцев"}{" "}
        (ст. 70 ТК РФ).
      </p>
      <p className="mt-5 border-t border-on-ink/15 pt-5 text-caption leading-relaxed text-on-ink/70">
        Испытание не может быть дольше трёх месяцев. Шесть допустимы только для руководителей, главных бухгалтеров, их заместителей и руководителей филиалов (ст. 70 ТК РФ).
      </p>
      <div aria-live="polite" className="mt-5 min-h-6 text-caption text-on-ink/80">
        {state === "accepted" && (
          <p className="flex items-center gap-2"><Check className="size-4" aria-hidden />Правка принята: в договоре 3 месяца.</p>
        )}
        {state === "rejected" && (
          <p className="flex items-center gap-2"><X className="size-4" aria-hidden />Правка отклонена: текст остался прежним.</p>
        )}
      </div>
      <div className="mt-4 flex flex-wrap gap-2">
        {state === "pending" ? (
          <>
            <button ref={acceptRef} type="button" className={filled} onClick={() => setState("accepted")}>Принять</button>
            <button type="button" className={outline} onClick={() => setState("rejected")}>Отклонить</button>
          </>
        ) : (
          <button type="button" className={outline} onClick={replay}>
            <RotateCcw className="size-4" aria-hidden />Показать ещё раз
          </button>
        )}
      </div>
    </figure>
  );
}
