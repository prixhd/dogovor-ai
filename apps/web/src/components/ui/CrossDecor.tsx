import { cn } from "@/lib/cn";

/**
 * Corner crosshair, drawn half outside the block's edge like a survey mark
 * (from Hirael Feature 08). The feature cards, the FAQ block and the final
 * call to action share it, so the new blocks read as one family. Its parent
 * must be `relative` and must not clip (no overflow-hidden).
 */
export function CrossDecor({ at, className }: { at: "top-start" | "bottom-end"; className?: string }) {
  return (
    <svg
      aria-hidden
      data-slot="cross"
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1"
      strokeLinecap="round"
      className={cn(
        "pointer-events-none absolute z-10 size-3.5 text-text-2",
        at === "top-start" ? "start-0 top-0 -translate-x-1/2 -translate-y-1/2" : "bottom-0 end-0 translate-x-1/2 translate-y-1/2",
        className,
      )}
    >
      <path d="M5 12h14" />
      <path d="M12 5v14" />
    </svg>
  );
}
