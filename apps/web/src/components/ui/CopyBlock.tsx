"use client";

import { useEffect, useState, type ReactNode } from "react";
import { Check, Copy } from "lucide-react";
import { cn } from "@/lib/cn";

/** A contact people copy with one click (owner, 05.12: like a code block in
 *  an AI chat). Not a link: nobody is sent off the site. */
export function CopyBlock({ label, value, icon, compact = false, wrap = false, className }: { label: string; value: string; icon?: ReactNode; compact?: boolean; wrap?: boolean; className?: string }) {
  const [copied, setCopied] = useState(false);
  useEffect(() => {
    if (!copied) return;
    const t = window.setTimeout(() => setCopied(false), 2000);
    return () => window.clearTimeout(t);
  }, [copied]);
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
      setCopied(true);
    } catch {
      // No clipboard (old browser, denied): the value stays visible to select.
    }
  };
  return (
    <button
      type="button"
      onClick={copy}
      data-testid="copy-block"
      data-value={value}
      title="Нажмите, чтобы скопировать"
      className={cn(
        "group flex w-full items-center justify-between gap-3 rounded-2xl border border-line bg-bg text-left transition-colors hover:border-accent/50 hover:bg-surface-2 focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent/20",
        compact ? "px-3 py-2" : "px-4 py-3",
        className,
      )}
    >
      <span className={cn("flex min-w-0", icon ? "items-center gap-3" : "flex-col")}>
        {icon}
        {/* With an icon the label stays as the accessible name only. */}
        {icon ? <span className="sr-only">{label}</span> : <span className="text-caption text-text-2">{label}</span>}
        <span className={cn("font-semibold", wrap ? "break-words" : "truncate", compact ? "text-sm" : "text-base")}>{value}</span>
      </span>
      <span aria-live="polite" className="flex shrink-0 items-center gap-1 text-caption text-text-2 group-hover:text-text">
        {copied ? <><Check className="size-4 text-success" aria-hidden />Скопировано</> : <><Copy className="size-4" aria-hidden /><span className="sr-only sm:not-sr-only">Копировать</span></>}
      </span>
    </button>
  );
}
