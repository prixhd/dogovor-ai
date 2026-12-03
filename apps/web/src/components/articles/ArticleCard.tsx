import Link from "next/link";
import { Newspaper } from "lucide-react";
import type { ArticleCard as Card } from "@/lib/articles";

const fmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric" });

/** Article card for the list. */
export function ArticleCard({ a }: { a: Card }) {
  return (
    <Link href={`/articles/${a.slug}`} className="group flex flex-col overflow-hidden rounded-[22px] border border-line bg-surface transition-[translate,box-shadow] hover:-translate-y-1 hover:shadow-lift">
      {a.cover ? (
        // eslint-disable-next-line @next/next/no-img-element
        <img src={a.cover} alt="" className="aspect-[16/9] w-full object-cover" loading="lazy" />
      ) : (
        <div className="grid aspect-[16/9] place-items-center bg-surface-2"><Newspaper className="size-8 text-text-2" aria-hidden /></div>
      )}
      <div className="flex flex-1 flex-col gap-2 p-5">
        {a.publishedAt && <p className="text-xs text-text-2">{fmt.format(new Date(a.publishedAt))}</p>}
        <h2 className="font-display text-lg font-bold leading-snug group-hover:text-accent-text">{a.title}</h2>
        <p className="line-clamp-3 text-sm text-text-2">{a.description}</p>
        {a.tags.length > 0 && <p className="mt-auto pt-2 text-xs text-text-2">{a.tags.map((t) => `#${t}`).join(" ")}</p>}
      </div>
    </Link>
  );
}
