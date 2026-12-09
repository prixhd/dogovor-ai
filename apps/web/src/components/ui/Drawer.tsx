"use client";

import { useEffect, useRef, type ReactNode } from "react";
import { cn } from "@/lib/cn";

type DrawerProps = { open: boolean; onClose: () => void; label: string; children: ReactNode; className?: string };

/**
 * Side panel for the phone menu, on the native <dialog> like Modal: Escape,
 * a focus trap, an inert page behind and focus back on the opener come from
 * the browser. A tap on the dimmed backdrop closes it.
 */
export function Drawer({ open, onClose, label, children, className }: DrawerProps) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const d = ref.current;
    if (!d) return;
    if (open && !d.open) d.showModal();
    if (!open && d.open) d.close();
  }, [open]);
  return (
    <dialog
      ref={ref}
      onClose={onClose}
      onClick={(e) => e.target === ref.current && ref.current.close()}
      aria-label={label}
      className={cn(
        "m-0 h-dvh max-h-none w-[290px] max-w-[85vw] overflow-y-auto overscroll-contain bg-bg p-0 text-text backdrop:bg-ink-block/30 open:animate-rise",
        className,
      )}
    >
      {children}
    </dialog>
  );
}
