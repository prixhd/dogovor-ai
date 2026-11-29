import { Check, Clock } from "lucide-react";
import { FreeCTA } from "./FreeCTA";
import { Tag } from "@/components/ui/Card";
import { cn } from "@/lib/cn";
import type { Plan } from "@/lib/tariffs";

/** Three tariff cards; paid ones are a preview with a disabled «Скоро» button. */
export function TariffCards({ plans }: { plans: Plan[] }) {
  return (
    <div className="grid gap-4 md:grid-cols-3">
      {plans.map((p) => (
        <section
          key={p.id}
          aria-labelledby={`tariff-${p.id}`}
          data-testid={`tariff-${p.id}`}
          className={cn("flex flex-col gap-5 rounded-3xl border bg-surface p-6 shadow-soft", p.soon ? "border-line" : "border-accent/50 ring-4 ring-accent/10")}
        >
          <div className="flex items-center justify-between gap-2">
            <h2 id={`tariff-${p.id}`} className="font-display text-xl font-bold">{p.name}</h2>
            {p.soon ? (
              // The disabled button below says «Скоро» to screen readers already.
              <Tag tone="amber" aria-hidden className="gap-1"><Clock className="size-3.5" />Скоро</Tag>
            ) : (
              <span className="rounded-full bg-accent px-2.5 py-0.5 text-[12px] font-semibold text-accent-ink">Сейчас</span>
            )}
          </div>
          <div>
            <p className={cn("font-display font-extrabold tracking-tight", p.soon ? "text-2xl text-text-2" : "text-4xl")}>{p.price}</p>
            <p className="mt-1 text-sm text-text-2">{p.note}</p>
          </div>
          <ul className="flex flex-1 flex-col gap-2.5 text-[15px]">
            {p.features.map((f) => (
              <li key={f} className="flex gap-2.5"><Check className={cn("mt-0.5 size-4 shrink-0", p.soon ? "text-text-2" : "text-success")} aria-hidden />{f}</li>
            ))}
          </ul>
          {p.soon ? (
            <>
              <button type="button" disabled aria-describedby={`tariff-${p.id}-soon`} className="h-11 w-full cursor-not-allowed rounded-full border border-line text-[15px] font-medium text-text-2">Скоро</button>
              <p id={`tariff-${p.id}-soon`} className="-mt-3 text-center text-xs text-text-2">Тариф появится позже, оплаты пока нет</p>
            </>
          ) : (
            <FreeCTA />
          )}
        </section>
      ))}
    </div>
  );
}
