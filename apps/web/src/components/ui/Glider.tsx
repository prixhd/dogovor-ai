"use client";

import { useLayoutEffect, useRef, useState } from "react";
import { cn } from "@/lib/cn";

type Box = { x: number; y: number; w: number; h: number };

/**
 * The sliding highlight of a segmented control. Put it as the first child of
 * the control (which needs `relative`); it finds the active button
 * (aria-selected or aria-pressed) and glides under it when the choice changes.
 * The buttons keep their own text colours and need `relative` to sit above it.
 * variant "line" is a 2px bar under the active tab instead of a filled pill.
 */
export function Glider({ className, variant = "fill" }: { className?: string; variant?: "fill" | "line" }) {
  const ref = useRef<HTMLSpanElement>(null);
  const [box, setBox] = useState<Box | null>(null);
  const [animate, setAnimate] = useState(false);

  useLayoutEffect(() => {
    const host = ref.current?.parentElement;
    if (!host) return;
    const place = () => {
      const active = host.querySelector<HTMLElement>('[aria-selected="true"], [aria-pressed="true"]');
      if (!active) return setBox(null);
      const line = variant === "line";
      setBox({ x: active.offsetLeft, y: line ? active.offsetTop + active.offsetHeight - 2 : active.offsetTop, w: active.offsetWidth, h: line ? 2 : active.offsetHeight });
    };
    place();
    // Glide only after the first placement: no slide in from the corner.
    const id = requestAnimationFrame(() => setAnimate(true));
    const mo = new MutationObserver(place);
    mo.observe(host, { subtree: true, attributes: true, attributeFilter: ["aria-selected", "aria-pressed"] });
    const ro = new ResizeObserver(place);
    ro.observe(host);
    return () => {
      cancelAnimationFrame(id);
      mo.disconnect();
      ro.disconnect();
    };
  }, [variant]);

  return (
    <span
      ref={ref}
      aria-hidden
      className={cn("pointer-events-none absolute left-0 top-0", animate && "transition-[transform,width,height,opacity,background-color] duration-300 ease-[cubic-bezier(.2,.8,.2,1)]", !box && "opacity-0", className)}
      style={box ? { transform: `translate(${box.x}px, ${box.y}px)`, width: box.w, height: box.h } : undefined}
    />
  );
}
