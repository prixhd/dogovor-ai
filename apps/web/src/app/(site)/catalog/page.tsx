import type { Metadata } from "next";
import Link from "next/link";
import { Suspense } from "react";
import { CatalogView } from "./CatalogView";
import { fetchCatalog } from "@/lib/catalog";
import { TemplateCard } from "@/components/catalog/TemplateCard";

// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

export const metadata: Metadata = {
  title: "Каталог документов",
  description: "Трудовой договор, аренда, купля-продажа, займ, оказание услуг, доверенность: заполните анкету и скачайте DOCX.",
  alternates: { canonical: "/catalog" },
};

export default async function CatalogPage() {
  const templates = await fetchCatalog();
  return (
    <div className="mx-auto max-w-[1240px] px-4 pb-28 pt-10 sm:px-6 sm:pt-14">
      <nav aria-label="Хлебные крошки" className="mb-6 flex items-center gap-2 text-sm text-text-2">
        <Link href="/" className="hover:text-text">Главная</Link>
        <span aria-hidden>•</span>
        <span className="text-text">Документы</span>
      </nav>
      <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Каталог документов</h1>
      <p className="mt-3 max-w-2xl text-lg text-text-2">Выберите документ: анкета займёт несколько минут, а лист документа будет собираться у вас на глазах.</p>
      {/* CatalogView reads the URL (useSearchParams), so the static page holds
          only this fallback: the same cards as plain links, for crawlers and
          for the moment before the interactive view takes over. */}
      <Suspense
        fallback={
          <section aria-labelledby="catalog-list-title" className="mt-8">
            <h2 id="catalog-list-title" className="sr-only">Шаблоны</h2>
            <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">{templates.map((t) => <TemplateCard key={t.slug} t={t} />)}</div>
          </section>
        }
      >
        <CatalogView templates={templates} />
      </Suspense>
    </div>
  );
}
