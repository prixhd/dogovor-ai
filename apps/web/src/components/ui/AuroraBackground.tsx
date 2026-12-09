import { cn } from "@/lib/cn";

type AuroraBackgroundProps = {
  /** Which side the glow is centred on; it fades out towards the other side. */
  corner?: "right" | "left";
  /** "page": stripes in the page colour. "ink": for the always-dark block. */
  tone?: "page" | "ink";
  /** Where the layer sits; rises 96px above the block by default. */
  className?: string;
};

/**
 * A slow, blurred aurora behind a block (after Aceternity's aurora-background,
 * owner 09.12), on the site tokens: AI blue with a hint of coral (styles:
 * `.aurora` in globals.css). A decorative layer only, not a wrapper: drop it
 * into a `relative isolate` block as the first child. It has no walls: the
 * wrapper clips only horizontally (no sideways scroll on phones), so the glow
 * may rise above the block (inside a block with `overflow-hidden`, such as
 * the dark AI panel, the block's own edges clip it instead), and the mask is
 * an ellipse inside the layer that fades out on every side. The tone picks the stripe colour for a page or an
 * always-dark block. It never renders <main> (the site layout owns it) and
 * stops moving under reduced motion. Used sparingly, so it stays a surprise.
 * Put it in a full-width parent, not inside a max-width container, or its
 * sides show on wide screens.
 */
export function AuroraBackground({ corner = "right", tone = "page", className }: AuroraBackgroundProps) {
  return (
    <div
      aria-hidden="true"
      className={cn("pointer-events-none absolute -z-10 overflow-x-clip", className ?? "inset-x-0 -top-24 bottom-0")}
    >
      <div className="aurora" data-corner={corner} data-tone={tone} />
    </div>
  );
}
