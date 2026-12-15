import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { Search } from "lucide-react";
import { ArticleCard } from "@/components/articles/ArticleCard";
import type { ArticleCard as Card } from "@/lib/articles";
import { cn } from "@/lib/cn";
import { firstParam } from "@/lib/sections";
import { articlesEnabled } from "@/lib/siteInfo";

export const metadata: Metadata = {
  title: "Статьи",
  description: "Статьи о договорах и документах: как составить, что проверить перед подписанием, какие нормы важны.",
  alternates: { canonical: "/articles" },
};
export const dynamic = "force-dynamic";

type Props = { searchParams: Promise<{ q?: string | string[]; tag?: string | string[] }> };

async function fetchArticles(q: string, tag: string): Promise<{ articles: Card[]; tags: string[] } | null> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const sp = new URLSearchParams();
  if (q) sp.set("q", q);
  if (tag) sp.set("tag", tag);
  try {
    const res = await fetch(`${base}/articles?${sp}`, { cache: "no-store", signal: AbortSignal.timeout(3000) });
    if (!res.ok) return null;
    const data = await res.json();
    return Array.isArray(data.articles) && Array.isArray(data.tags) ? data : null;
  } catch {
    return null;
  }
}

export default async function ArticlesPage({ searchParams }: Props) {
  if (!articlesEnabled()) notFound(); // NEXT_PUBLIC_ARTICLES=0 turns the section off
  const sp = await searchParams;
  const q = firstParam(sp.q).slice(0, 100);
  const tag = firstParam(sp.tag).slice(0, 30);
  const data = await fetchArticles(q, tag);
  const { articles, tags } = data ?? { articles: [], tags: [] };
  const tagHref = (t: string) => `/articles?${new URLSearchParams({ ...(q ? { q } : {}), ...(t ? { tag: t } : {}) })}`;
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-8 px-4 py-10 sm:px-6 lg:py-14">
      <header className="flex max-w-3xl flex-col gap-3">
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Статьи</h1>
        <p className="text-lg text-text-2">Как составить договор, что проверить перед подписанием и какие нормы важны.</p>
      </header>
      <form role="search" action="/articles" className="flex h-12 max-w-xl items-center gap-3 rounded-full border border-line bg-surface px-5 focus-within:border-ai focus-within:ring-4 focus-within:ring-ai/15">
        <Search className="size-5 text-text-2" aria-hidden />
        <label htmlFor="articles-q" className="sr-only">Поиск по статьям</label>
        <input id="articles-q" name="q" defaultValue={q} placeholder="Поиск по статьям…" className="h-full flex-1 bg-transparent outline-none" />
        {tag && <input type="hidden" name="tag" value={tag} />}
      </form>
      {tags.length > 0 && (
        <nav aria-label="Теги" className="flex flex-wrap gap-2">
          <Link href={tagHref("")} aria-current={!tag ? "page" : undefined} className={cn("rounded-full border px-3 py-1.5 text-sm", !tag ? "border-text bg-text text-bg" : "border-line text-text-2 hover:text-text")}>Все</Link>
          {tags.map((t) => (
            <Link key={t} href={tagHref(t)} aria-current={tag === t ? "page" : undefined} className={cn("rounded-full border px-3 py-1.5 text-sm", tag === t ? "border-text bg-text text-bg" : "border-line text-text-2 hover:text-text")}>#{t}</Link>
          ))}
        </nav>
      )}
      {!data ? (
        <p role="status" className="rounded-3xl border border-line bg-surface px-6 py-12 text-text-2">Не удалось загрузить статьи. Обновите страницу через несколько минут.</p>
      ) : articles.length === 0 ? (
        <p className="rounded-3xl border border-dashed border-line bg-surface px-6 py-12 text-text-2">{q || tag ? "Ничего не нашлось. Попробуйте другой запрос или тег." : "Статьи скоро появятся."}</p>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{articles.map((a) => <ArticleCard key={a.slug} a={a} />)}</div>
      )}
    </div>
  );
}
