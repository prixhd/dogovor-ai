"use client";

import Link from "next/link";
import { useId, type PointerEvent, type ReactNode } from "react";
import { cn } from "@/lib/cn";
import { CrossDecor } from "./CrossDecor";

/*
 * A feature card after Hirael Feature 08 (MIT, Mohammad Shehadeh; owner,
 * 08.12): hairlines that run past the card edges like a survey grid, two
 * corner crosshairs, a spotlight that follows the pointer. Rebuilt on the
 * site's tokens (line, surface, accent) without shadcn's Badge or cva.
 * Only the pointer handler needs the client; the text comes from the page.
 */

type CardProps = {
  /** A ready element (<FileText />): a server page cannot pass a component
   *  function to a client component. */
  icon: ReactNode;
  title: string;
  children: ReactNode;
  /** The whole card is a link (home page entry points). */
  href?: string;
  /** li inside a FeatureGrid list, div otherwise. */
  as?: "div" | "li";
  level?: 2 | 3;
  /** A small mark in the top corner, e.g. the step number. */
  mark?: string;
  className?: string;
  "data-testid"?: string;
};

function follow(e: PointerEvent<HTMLElement>) {
  const r = e.currentTarget.getBoundingClientRect();
  e.currentTarget.style.setProperty("--mx", `${e.clientX - r.left}px`);
  e.currentTarget.style.setProperty("--my", `${e.clientY - r.top}px`);
}

export function FeatureCard({ icon, title, children, href, as = "div", level = 3, mark, className, "data-testid": testId }: CardProps) {
  const Heading = level === 2 ? "h2" : "h3";
  const id = useId();
  const body = (
    <>
      {/* Spotlight: the accent at 14 %, fades in on hover at --mx/--my. */}
      <span aria-hidden className="pointer-events-none absolute inset-0 rounded-[inherit] bg-[radial-gradient(circle_200px_at_var(--mx)_var(--my),color-mix(in_oklch,var(--accent)_14%,transparent),transparent_70%)] opacity-0 transition-opacity duration-300 group-hover:opacity-100" />
      <span aria-hidden className="absolute -inset-y-4 -start-px w-px bg-line" />
      <span aria-hidden className="absolute -inset-y-4 -end-px w-px bg-line" />
      <span aria-hidden className="absolute -inset-x-4 -top-px h-px bg-line" />
      <span aria-hidden className="absolute -inset-x-4 -bottom-px h-px bg-line" />
      <CrossDecor at="top-start" />
      <CrossDecor at="bottom-end" />
      {mark && <span aria-hidden className="absolute end-5 top-5 font-display text-sm font-bold tabular-nums text-text-2">{mark}</span>}
      <span aria-hidden data-slot="feature-icon" className="relative z-10 flex w-fit items-center justify-center rounded-xl border border-line bg-surface-2/60 p-3 text-text transition-colors duration-300 group-hover:border-accent/40 [&_svg]:size-5 [&_svg]:stroke-[1.5]">
        {icon}
      </span>
      {/* div, not span: a heading may not sit in an inline element. */}
      <div className="relative z-10 flex flex-col gap-2">
        <Heading id={`${id}-t`} className="font-display text-lg font-bold">{title}</Heading>
        <div id={`${id}-d`} className="text-sm leading-relaxed text-text-2">{children}</div>
      </div>
    </>
  );
  // isolate: the z-10 inside (icon, text, crosses) stays inside the card and
  // never climbs over the pinned section headings.
  const cls = cn(
    "group relative isolate flex h-full flex-col gap-6 rounded-2xl bg-surface px-6 pb-6 pt-8",
    // A faint accent glow from the top left corner, as in the original.
    "bg-[radial-gradient(50%_80%_at_25%_0%,color-mix(in_oklch,var(--accent)_7%,transparent),transparent)]",
    href && "transition-[translate,box-shadow] duration-200 hover:-translate-y-0.5 hover:shadow-soft focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50",
    className,
  );
  if (href) {
    const link = <Link href={href} aria-labelledby={`${id}-t`} aria-describedby={`${id}-d`} data-testid={testId} data-slot="feature-card" onPointerMove={follow} className={cls}>{body}</Link>;
    return as === "li" ? <li className="list-none">{link}</li> : link;
  }
  const Tag = as;
  return <Tag data-testid={testId} data-slot="feature-card" onPointerMove={follow} className={cls}>{body}</Tag>;
}

/**
 * The grid the cards stand in: a wide gap so the hairlines read as a grid.
 * The lines and crosses stick out 16 px, so the grid keeps 16 px of room on
 * the sides and clips only horizontally (no sideways scroll on a phone).
 */
export function FeatureGrid({ as: Tag = "div", className, children, "aria-label": label, "aria-labelledby": labelledBy }: { as?: "div" | "ul" | "ol" | "nav"; className?: string; children: ReactNode; "aria-label"?: string; "aria-labelledby"?: string }) {
  return (
    <div className="-mx-4 overflow-x-clip px-4 py-4">
      <Tag aria-label={label} aria-labelledby={labelledBy} className={cn("grid gap-8", className)}>{children}</Tag>
    </div>
  );
}
