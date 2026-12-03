import { ShieldAlert, ShieldCheck } from "lucide-react";
import { cn } from "@/lib/cn";

/** An article cited by AI: green when it is in the norms base, red otherwise. */
export function NormChip({ norm, verified }: { norm: string; verified?: boolean }) {
  // Only an article confirmed by the norms base is shown as verified.
  const ok = verified === true;
  return (
    <span
      title={ok ? "Есть в базе норм" : "Нормы нет в нашей базе: не подтверждено"}
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold",
        ok ? "bg-tag-green text-tag-green-fg" : "bg-tag-coral text-tag-coral-fg",
      )}
    >
      {ok ? <ShieldCheck className="size-3.5" /> : <ShieldAlert className="size-3.5" />}
      {norm}
      {!ok && ", не подтверждено"}
    </span>
  );
}
