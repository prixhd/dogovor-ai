"use client";

import { useEffect, type RefObject } from "react";

/**
 * Closes a popup (menu, dropdown) on Escape or a tap/click outside `ref`.
 * Touch screens have no mouseleave, so this is the only way out there.
 * Escape also returns focus to `returnFocus` (the button that opened it).
 */
export function useDismiss(open: boolean, ref: RefObject<HTMLElement | null>, close: () => void, returnFocus?: RefObject<HTMLElement | null>) {
  useEffect(() => {
    if (!open) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      close();
      returnFocus?.current?.focus();
    };
    const onPointer = (e: PointerEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) close();
    };
    document.addEventListener("keydown", onKey);
    document.addEventListener("pointerdown", onPointer);
    return () => {
      document.removeEventListener("keydown", onKey);
      document.removeEventListener("pointerdown", onPointer);
    };
  }, [open, ref, close, returnFocus]);
}
