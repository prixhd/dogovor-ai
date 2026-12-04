import { Info } from "lucide-react";
import { cn } from "@/lib/cn";

/** Client, 04.12: the AI check may miss risks; a lawyer is the reliable way. */
export const AI_CHECK_WARNING = "ИИ может ошибаться и пропустить риски. Для надёжной проверки обратитесь к юристу.";

/** A calm notice next to the AI check: what it can miss and who checks reliably. */
export function AICheckWarning({ className }: { className?: string }) {
  return (
    <p className={cn("flex gap-2.5 rounded-2xl border border-line bg-surface-2/60 px-4 py-3 text-sm text-text-2", className)}>
      <Info className="mt-0.5 size-4 shrink-0 text-text-2" aria-hidden />
      {AI_CHECK_WARNING}
    </p>
  );
}
