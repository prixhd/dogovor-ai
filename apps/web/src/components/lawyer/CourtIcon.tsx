import { cn } from "@/lib/cn";

/** A courthouse: pediment, three columns, steps (client, 04.12: «картинка где 3 колонны»). */
export function CourtIcon({ className }: { className?: string }) {
  return (
    <svg viewBox="0 0 96 96" className={cn("size-24", className)} data-testid="court-icon" role="img" aria-label="Здание суда">
      <path d="M48 8 10 30h76L48 8Z" fill="var(--accent)" />
      <rect x="14" y="32" width="68" height="7" rx="2" fill="currentColor" />
      {[22, 44, 66].map((x) => (
        <g key={x} fill="currentColor">
          <rect x={x - 2} y="42" width="12" height="4" rx="1" />
          <rect x={x} y="46" width="8" height="28" rx="1.5" />
          <rect x={x - 2} y="74" width="12" height="4" rx="1" />
        </g>
      ))}
      <rect x="10" y="80" width="76" height="5" rx="2" fill="currentColor" />
      <rect x="4" y="87" width="88" height="5" rx="2" fill="currentColor" />
    </svg>
  );
}
