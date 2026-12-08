"use client";

import { useEffect, useRef, type PointerEvent, type ReactNode } from "react";

/**
 * Moves the feature cards' spotlight to the mouse. One delegated listener on
 * the grid keeps the cards themselves server components (/simplify 08.12);
 * the card's box is read and --mx/--my written at most once per frame, and a
 * finger or pen (no hover, no spotlight) is ignored.
 */
export function SpotlightArea({ className, children }: { className?: string; children: ReactNode }) {
  const frame = useRef(0);
  const last = useRef<{ el: HTMLElement; x: number; y: number } | null>(null);
  useEffect(() => () => cancelAnimationFrame(frame.current), []);

  const move = (e: PointerEvent<HTMLDivElement>) => {
    if (e.pointerType !== "mouse") return;
    const el = (e.target as Element).closest<HTMLElement>("[data-slot=feature-card]");
    if (!el) return;
    last.current = { el, x: e.clientX, y: e.clientY };
    if (frame.current) return;
    frame.current = requestAnimationFrame(() => {
      frame.current = 0;
      const p = last.current;
      if (!p) return;
      const r = p.el.getBoundingClientRect();
      p.el.style.setProperty("--mx", `${p.x - r.left}px`);
      p.el.style.setProperty("--my", `${p.y - r.top}px`);
    });
  };

  return <div className={className} onPointerMove={move}>{children}</div>;
}
