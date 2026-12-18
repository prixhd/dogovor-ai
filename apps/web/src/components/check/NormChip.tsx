import { ShieldAlert, ShieldCheck } from "lucide-react";
import { cn } from "@/lib/cn";

/** An article cited by AI: green when it is in the norms base, red otherwise. */
export function NormChip({ norm, verified, title }: { norm: string; verified?: boolean; title?: string }) {
  // Only an article confirmed by the norms base is shown as verified.
  const ok = verified === true;
  return (
    <span
      title={ok ? `${title ? `${title}: ` : ""}есть в базе норм. Правильность вывода не проверена` : "Ссылка не найдена в нашей базе: не подтверждено"}
      className={cn(
        "inline-flex items-center gap-1 rounded-full px-2.5 py-1 text-xs font-semibold",
        ok ? "bg-tag-green text-tag-green-fg" : "bg-tag-coral text-tag-coral-fg",
      )}
    >
      {ok ? <ShieldCheck className="size-3.5" /> : <ShieldAlert className="size-3.5" />}
      {norm}
      {ok ? ", есть в базе" : ", не подтверждено"}
    </span>
  );
}

/** Matching a reference does not assess the legal reasoning around it. */
export function CitationNotice() {
  return <span className="block w-full text-xs font-normal text-text-2">Наличие статьи в базе не подтверждает правильность вывода ИИ или применимость нормы к вашей ситуации.</span>;
}
