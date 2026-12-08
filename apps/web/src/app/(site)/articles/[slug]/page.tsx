import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { cache } from "react";
import { FileText } from "lucide-react";
import { articleJsonLd, type Heading } from "@/lib/articles";
import { SHARE_IMAGE, jsonLdHtml, siteUrl } from "@/lib/seo";
import { articlesEnabled } from "@/lib/siteInfo";

type Article = { slug: string; title: string; cover: string; seoTitle: string; tags: string[]; authorName: string; publishedAt?: string; updatedAt: string };
type Data = { article: Article; description: string; html: string; toc: Heading[]; templates: { slug: string; title: string }[] };
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;
// No pages at build time (no API then); each article is cached on its first visit.
export async function generateStaticParams() {
  return [];
}

/**
 * One request per page render (metadata and page share it). Only a real 404
 * means «no such article»; an API error or timeout is thrown, so a published
 * article never turns into a cached «not found».
 */
const fetchArticle = cache(async (slug: string): Promise<Data | null> => {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  const res = await fetch(`${base}/articles/${encodeURIComponent(slug)}`, { signal: AbortSignal.timeout(5000) });
  if (res.status === 404) return null;
  if (!res.ok) throw new Error(`articles API: ${res.status}`);
  return (await res.json()) as Data;
});

type Props = { params: Promise<{ slug: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  if (!articlesEnabled()) return { title: "Страница не найдена", robots: { index: false } };
  const d = await fetchArticle((await params).slug);
  if (!d) return { title: "Статья не найдена", robots: { index: false } };
  const a = d.article;
  return {
    title: a.seoTitle || a.title,
    description: d.description,
    alternates: { canonical: `/articles/${a.slug}` },
    openGraph: { title: a.seoTitle || a.title, description: d.description, type: "article", images: [a.cover || SHARE_IMAGE], ...(a.publishedAt ? { publishedTime: a.publishedAt } : {}) },
  };
}

const fmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "long", year: "numeric" });

export default async function ArticlePage({ params }: Props) {
  if (!articlesEnabled()) notFound(); // NEXT_PUBLIC_ARTICLES=0 turns the section off
  const d = await fetchArticle((await params).slug);
  if (!d) notFound();
  const a = d.article;
  const base = siteUrl();
  const ld = articleJsonLd({ ...a, description: d.description }, `${base}/articles/${a.slug}`, base);
  return (
    <article className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[minmax(0,1fr)_280px] lg:py-14">
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdHtml(ld) }} />
      <div className="flex min-w-0 max-w-3xl flex-col gap-6">
        <nav aria-label="Хлебные крошки" className="flex items-center gap-2 text-sm text-text-2">
          <Link href="/articles" className="hover:text-text">Статьи</Link>
          <span aria-hidden>•</span>
          <span className="truncate text-text">{a.title}</span>
        </nav>
        <header className="flex flex-col gap-3">
          <h1 className="font-display text-3xl font-extrabold leading-tight tracking-tight sm:text-4xl">{a.title}</h1>
          <p className="text-sm text-text-2">
            {a.publishedAt && fmt.format(new Date(a.publishedAt))}
            {a.authorName && `, ${a.authorName}`}
          </p>
          {a.tags.length > 0 && (
            <p className="flex flex-wrap gap-2">{a.tags.map((t) => <Link key={t} href={`/articles?tag=${encodeURIComponent(t)}`} className="rounded-full bg-surface-2 px-3 py-1 text-xs text-text-2 hover:text-text">#{t}</Link>)}</p>
          )}
        </header>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        {a.cover && <img src={a.cover} alt="" fetchPriority="high" className="aspect-[16/9] w-full rounded-3xl object-cover" />}
        {d.toc.length >= 2 && (
          <details className="rounded-2xl border border-line bg-surface p-4 lg:hidden">
            <summary className="cursor-pointer font-semibold">Содержание</summary>
            <Toc toc={d.toc} />
          </details>
        )}
        <div className="article-body" data-testid="article-body" dangerouslySetInnerHTML={{ __html: d.html }} />
      </div>
      <aside className="flex flex-col gap-4 lg:sticky lg:top-24 lg:self-start">
        {d.toc.length >= 2 && (
          <nav aria-label="Содержание" className="hidden rounded-2xl border border-line bg-surface p-4 lg:block">
            <p className="mb-2 font-semibold">Содержание</p>
            <Toc toc={d.toc} />
          </nav>
        )}
        {d.templates.length > 0 && (
          <section aria-labelledby="make-doc" className="flex flex-col gap-3 rounded-2xl border border-accent/40 bg-surface p-4" data-testid="article-templates">
            <h2 id="make-doc" className="font-display text-lg font-bold">Составить документ</h2>
            {d.templates.map((t) => (
              <Link key={t.slug} href={`/c/${t.slug}`} className="flex items-center gap-2 rounded-xl px-2 py-2 text-sm font-medium hover:bg-surface-2">
                <FileText className="size-4 shrink-0 text-accent" aria-hidden />
                <span className="flex-1">{t.title}</span>
              </Link>
            ))}
          </section>
        )}
      </aside>
    </article>
  );
}

function Toc({ toc }: { toc: Heading[] }) {
  return (
    <ol className="mt-2 flex flex-col gap-1.5 text-sm">
      {toc.map((h) => (
        <li key={h.id} className={h.level === 3 ? "pl-4" : ""}>
          <a href={`#${h.id}`} className="text-text-2 hover:text-text">{h.text}</a>
        </li>
      ))}
    </ol>
  );
}
