import Link from "next/link";
import type { ReactNode } from "react";
import { Clock } from "lucide-react";

type Props = { icon: ReactNode; title: string; lead: string; points: string[] };

/** Section page that is announced in the navigation but not built yet. */
export function ComingSoon({ icon, title, lead, points }: Props) {
  return (
    <div className="mx-auto max-w-[1240px] px-4 py-16 sm:px-6 sm:py-24">
      {/* Left edge matches the header grid; the text column stays readable. */}
      <div className="flex max-w-3xl flex-col items-start gap-6">
      <span className="grid size-14 place-items-center rounded-2xl bg-surface shadow-lift">{icon}</span>
      <span className="inline-flex items-center gap-2 rounded-full bg-[#fbeccb] px-3 py-1 text-[13px] font-semibold text-[#8a5a00] dark:bg-[#33280f] dark:text-[#f3c66b]"><Clock className="size-4" />Раздел появится скоро</span>
      <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">{title}</h1>
      <p className="text-lg text-text-2">{lead}</p>
      <ul className="flex flex-col gap-2 text-[15px]">
        {points.map((p) => <li key={p} className="flex gap-2"><span className="mt-2 size-1.5 shrink-0 rounded-full bg-accent" />{p}</li>)}
      </ul>
      <div className="flex flex-wrap gap-3">
        <Link href="/catalog" className="inline-flex h-11 items-center rounded-full bg-accent px-5 font-medium text-accent-ink hover:bg-accent-hover">Составить документ</Link>
        <Link href="/ai" className="inline-flex h-11 items-center rounded-full border border-line bg-surface px-5 font-medium hover:bg-surface-2">Спросить ИИ</Link>
      </div>
      </div>
    </div>
  );
}
