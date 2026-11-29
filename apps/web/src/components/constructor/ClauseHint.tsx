"use client";

import { useId, useState } from "react";
import { HelpCircle } from "lucide-react";

/**
 * "?" next to a clause: shows a plain-language explanation on hover, keyboard
 * focus or tap (brief: «вопросики к пунктам при наведении дают пояснение»).
 * The tooltip spans the clause width, so it never leaves the sheet on phones.
 */
export function ClauseHint({ text, label }: { text: string; label: string }) {
  const [open, setOpen] = useState(false);
  const id = useId();
  return (
    <>
      <button
        type="button"
        aria-label={label}
        aria-describedby={open ? id : undefined}
        aria-expanded={open}
        onMouseEnter={() => setOpen(true)}
        onMouseLeave={() => setOpen(false)}
        onFocus={() => setOpen(true)}
        onBlur={() => setOpen(false)}
        onClick={() => setOpen((v) => !v)}
        onKeyDown={(e) => e.key === "Escape" && setOpen(false)}
        className="ml-1 inline-grid size-[18px] translate-y-[-1px] place-items-center rounded-full align-middle text-[#4f6bff] opacity-70 transition-opacity hover:opacity-100 focus-visible:opacity-100 [font-family:var(--font-inter)]"
        data-testid="clause-hint"
      >
        <HelpCircle className="size-[15px]" aria-hidden />
      </button>
      {open && (
        <span
          id={id}
          role="tooltip"
          className="absolute inset-x-0 top-full z-20 mt-1 block rounded-xl border border-[#d9defa] bg-[#f4f6ff] px-3.5 py-2.5 text-left text-[13px] leading-relaxed text-[#1f2a5c] shadow-lg [font-family:var(--font-inter)]"
        >
          {text.replace(/\s+/g, " ")}
        </span>
      )}
    </>
  );
}
