import { cn } from "@/lib/cn";

// The rosette (lib/guilloche.ts) painted in the current text color through a
// CSS mask: one cached request instead of ~170 KB of inline SVG per copy.
const mask = "url(/guilloche.svg) center / contain no-repeat";

export function Guilloche({ className }: { className?: string }) {
  return <div aria-hidden className={cn("aspect-square bg-current", className)} style={{ mask, WebkitMask: mask }} />;
}
