"use client";

import { useCallback, useEffect, useId, useRef, useState } from "react";
import { HelpCircle } from "lucide-react";

const CLOSE_DELAY_MS = 300;

/**
 * "?" next to a clause: shows a plain-language explanation (brief: «вопросики
 * к пунктам при наведении дают пояснение»).
 *
 * - Mouse hover opens it; it closes with a short delay, so the pointer can
 *   travel to the tooltip and stay on it (WCAG 1.4.13).
 * - Keyboard focus (focus-visible) opens it.
 * - Click / tap / Enter pins it open; the same action again closes it.
 * - Esc, a tap or click outside, or moving focus away closes it.
 *
 * Touch taps do not trigger the hover path (pointerType check), so a tap never
 * opens and immediately closes the tooltip. The tooltip spans the clause
 * width, so it never leaves the sheet on phones.
 */
export function ClauseHint({ text, label }: { text: string; label: string }) {
  const [open, setOpen] = useState(false);
  const pinned = useRef(false);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const btn = useRef<HTMLButtonElement>(null);
  const tip = useRef<HTMLSpanElement>(null);
  const id = useId();

  const cancelClose = useCallback(() => {
    if (timer.current) clearTimeout(timer.current);
    timer.current = null;
  }, []);
  const close = useCallback(() => {
    cancelClose();
    pinned.current = false;
    setOpen(false);
  }, [cancelClose]);
  const scheduleClose = () => {
    cancelClose();
    if (pinned.current) return;
    timer.current = setTimeout(close, CLOSE_DELAY_MS);
  };
  const onMouseEnter = (e: React.PointerEvent) => {
    if (e.pointerType !== "mouse") return;
    cancelClose();
    setOpen(true);
  };
  const onMouseLeave = (e: React.PointerEvent) => {
    if (e.pointerType === "mouse") scheduleClose();
  };

  // While open: Esc and a press outside the button and tooltip close it.
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => e.key === "Escape" && close();
    const onDown = (e: PointerEvent) => {
      const t = e.target as Node;
      if (!btn.current?.contains(t) && !tip.current?.contains(t)) close();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onDown);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onDown);
    };
  }, [open, close]);

  useEffect(() => cancelClose, [cancelClose]);

  return (
    <>
      <button
        ref={btn}
        type="button"
        aria-label={label}
        aria-describedby={open ? id : undefined}
        onPointerEnter={onMouseEnter}
        onPointerLeave={onMouseLeave}
        onFocus={(e) => {
          if (e.currentTarget.matches(":focus-visible")) setOpen(true);
        }}
        onBlur={(e) => {
          if (!tip.current?.contains(e.relatedTarget as Node | null)) close();
        }}
        onClick={() => {
          if (pinned.current) return close();
          pinned.current = true;
          cancelClose();
          setOpen(true);
        }}
        className="ml-1 inline-grid size-[18px] translate-y-[-1px] place-items-center rounded-full align-middle text-[#4f6bff] opacity-70 transition-opacity hover:opacity-100 focus-visible:opacity-100 [font-family:var(--font-inter)]"
        data-testid="clause-hint"
      >
        <HelpCircle className="size-[15px]" aria-hidden />
      </button>
      {open && (
        // Paper colours on purpose: the hint lives on the document sheet,
        // which stays white in both themes (.doc-sheet), so site tokens would
        // turn it dark on white paper in the dark theme.
        <span
          ref={tip}
          id={id}
          role="tooltip"
          onPointerEnter={onMouseEnter}
          onPointerLeave={onMouseLeave}
          // Keep focus on the button when the user clicks inside the tooltip.
          onMouseDown={(e) => e.preventDefault()}
          className="absolute inset-x-0 top-full z-20 mt-1 block rounded-xl border border-[#d9defa] bg-[#f4f6ff] px-3.5 py-2.5 text-left text-caption font-normal leading-relaxed text-[#1f2a5c] shadow-lg [font-family:var(--font-inter)]"
        >
          {text.replace(/\s+/g, " ").trim()}
        </span>
      )}
    </>
  );
}
