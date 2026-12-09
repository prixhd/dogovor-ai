import { cn } from "@/lib/cn";

type AuroraBackgroundProps = {
  /** Which top corner glows; the light fades out towards the opposite side. */
  corner?: "right" | "left";
  /** Where the layer sits; covers the whole block by default. */
  className?: string;
};

/**
 * A slow, blurred aurora behind a block (after Aceternity's aurora-background,
 * owner 09.12), on the site tokens: AI blue with a hint of coral, striped with
 * the page colour so it reads in both themes (styles: `.aurora` in
 * globals.css). A decorative layer only, not a wrapper: drop it into a
 * `relative isolate` block as the first child. It never renders <main> (the
 * site layout owns it) and stops moving under reduced motion. Used sparingly,
 * one or two blocks per page, so it stays a surprise.
 */
export function AuroraBackground({ corner = "right", className }: AuroraBackgroundProps) {
  return (
    <div aria-hidden="true" className={cn("pointer-events-none absolute -z-10 overflow-hidden", className ?? "inset-0")}>
      <div className="aurora" data-corner={corner} />
    </div>
  );
}
