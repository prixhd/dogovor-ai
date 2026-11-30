import Link from "next/link";
import { ArrowUpRight, Briefcase, ClipboardCheck, FileSignature, Gift, Handshake, Home, KeyRound, Scale, Wallet, Clock, ListChecks } from "lucide-react";
import { Tag } from "@/components/ui/Card";
import { categories, type TemplateSummary } from "@/lib/catalog";
import { cn } from "@/lib/cn";

const icons: Record<string, typeof Briefcase> = { labor: Briefcase, services: Handshake, realty: Home, sale: KeyRound, finance: Wallet, power: FileSignature, gift: Gift, claims: Scale, docs: ClipboardCheck };
const tints: Record<string, string> = {
  labor: "bg-[#e3e8ff] text-[#3048c9] dark:bg-[#1d2340] dark:text-[#a9b8ff]",
  services: "bg-[#ece4ff] text-[#5b3bc4] dark:bg-[#271f3d] dark:text-[#c3b1ff]",
  realty: "bg-[#dcf3e9] text-[#1d7a57] dark:bg-[#15302a] dark:text-[#7fe0b6]",
  sale: "bg-[#fbeccb] text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]",
  finance: "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
  power: "bg-surface-2 text-text",
  gift: "bg-[#ece4ff] text-[#5b3bc4] dark:bg-[#271f3d] dark:text-[#c3b1ff]",
  claims: "bg-[#fde3df] text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]",
  docs: "bg-surface-2 text-text",
};

export function TemplateCard({ t, layout = "grid" }: { t: TemplateSummary; layout?: "grid" | "list" }) {
  const Icon = icons[t.category] ?? FileSignature;
  const cat = categories[t.category];
  if (layout === "list") {
    return (
      <Link href={`/c/${t.slug}`} className="group flex items-center gap-4 rounded-2xl border border-line bg-surface p-4 transition-all hover:-translate-y-0.5 hover:shadow-lift">
        <span className={cn("grid size-12 shrink-0 place-items-center rounded-xl", tints[t.category])}><Icon className="size-5" /></span>
        <span className="flex min-w-0 flex-1 flex-col">
          <span className="font-display text-base font-bold">{t.title}</span>
          <span className="truncate text-sm text-text-2">{t.description}</span>
        </span>
        {cat && <Tag tone={cat.tone} className="hidden sm:inline-flex">{cat.label}</Tag>}
        <span className="hidden w-20 text-right text-sm text-text-2 md:block">~{t.minutes} мин</span>
        <ArrowUpRight className="size-5 text-text-2 transition-transform group-hover:-translate-y-0.5 group-hover:translate-x-0.5 group-hover:text-accent" />
      </Link>
    );
  }
  // A document card looks like the first page of the document itself.
  return (
    <Link href={`/c/${t.slug}`} className="group flex flex-col gap-4 rounded-2xl border border-line bg-surface p-6 transition-shadow duration-200 hover:shadow-lift">
      <div className="flex items-center gap-2">
        <span className={cn("grid size-8 place-items-center rounded-lg", tints[t.category])}><Icon className="size-4" /></span>
        {cat && <Tag tone={cat.tone}>{cat.label}</Tag>}
        {t.status === "draft" && <Tag tone="gray">черновик</Tag>}
      </div>
      <div className="flex flex-1 flex-col gap-2 border-t border-line pt-4">
        <h3 className="font-serif text-[19px] font-bold leading-snug group-hover:text-accent">{t.title}</h3>
        <p className="line-clamp-3 text-sm leading-relaxed text-text-2">{t.description}</p>
      </div>
      <div className="flex items-center gap-4 text-[13px] text-text-2">
        <span className="flex items-center gap-1"><Clock className="size-3.5" aria-hidden />~{t.minutes} мин</span>
        <span className="flex items-center gap-1"><ListChecks className="size-3.5" aria-hidden />{t.fieldsCount} полей</span>
      </div>
    </Link>
  );
}
