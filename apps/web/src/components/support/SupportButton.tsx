"use client";

import { LifeBuoy } from "lucide-react";
import { buttonClass } from "@/components/ui/Button";
import { cn } from "@/lib/cn";
import type { Topic } from "@/lib/support";
import { useSupport } from "./SupportProvider";

/** A help button on a page: opens the widget on a topic (and category). */
export function SupportButton({ topic, category, variant = "primary", className, children }: { topic?: Topic | "contacts"; category?: string; variant?: "primary" | "secondary"; className?: string; children: React.ReactNode }) {
  const { open } = useSupport();
  return (
    <button type="button" onClick={() => open({ topic, category })} className={buttonClass(variant, "lg", cn("max-w-full", className))}>
      <LifeBuoy className="size-4" aria-hidden />
      {children}
    </button>
  );
}
