import type { ComponentProps } from "react";
import { cn } from "@/lib/cn";

export function Card({ className, ...rest }: ComponentProps<"div">) {
  return <div className={cn("rounded-2xl border border-line bg-surface shadow-soft", className)} {...rest} />;
}

/** Tag colors by tone; the category tints of template cards use the same. */
export const tagTones = {
  coral: "bg-tag-coral text-tag-coral-fg",
  blue: "bg-tag-blue text-tag-blue-fg",
  green: "bg-tag-green text-tag-green-fg",
  amber: "bg-tag-amber text-tag-amber-fg",
  violet: "bg-tag-violet text-tag-violet-fg",
  gray: "bg-surface-2 text-text-2",
} as const;

export type TagTone = keyof typeof tagTones;

export function Tag({ tone = "gray", className, ...rest }: ComponentProps<"span"> & { tone?: TagTone }) {
  return <span className={cn("inline-flex h-6 items-center gap-1 whitespace-nowrap rounded-full px-2.5 text-xs font-semibold tracking-wide", tagTones[tone], className)} {...rest} />;
}

export function Skeleton({ className }: { className?: string }) {
  return <div aria-hidden className={cn("skeleton rounded-xl", className)} />;
}
