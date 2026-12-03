import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { Mode } from "@/components/constructor/Constructor";
import { ConstructorLoader } from "@/components/constructor/ConstructorLoader";
import { SHARE_IMAGE, breadcrumbJsonLd, jsonLdHtml } from "@/lib/seo";
import type { Template } from "@/lib/template";

async function fetchTemplate(slug: string): Promise<Template | null> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/templates/${encodeURIComponent(slug)}`, { cache: "no-store" });
    if (!res.ok) return null;
    return ((await res.json()) as { template: Template }).template;
  } catch {
    return null;
  }
}

type Props = { params: Promise<{ slug: string }>; searchParams: Promise<{ doc?: string; mode?: string }> };

export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const t = await fetchTemplate((await params).slug);
  if (!t) return { title: "Документ", robots: { index: false } };
  return {
    title: `${t.title}: заполнить онлайн`,
    description: t.description,
    alternates: { canonical: `/c/${t.slug}` },
    openGraph: { title: `${t.title}: образец и конструктор`, description: t.description, type: "website", images: [SHARE_IMAGE] },
  };
}

export default async function ConstructorPage({ params, searchParams }: Props) {
  const { slug } = await params;
  const sp = await searchParams;
  const t = await fetchTemplate(slug);
  const docId = sp.doc && /^[0-9a-f-]{36}$/.test(sp.doc) ? sp.doc : null;
  // A saved document can still open after its template was unpublished:
  // the loader fetches the document's own version.
  if (!t && !docId) notFound();
  const mode: Mode = sp.mode === "cards" || sp.mode === "ai" ? sp.mode : "form";
  const loader = <ConstructorLoader key={docId ?? "new"} template={t} slug={slug} docId={docId} initialMode={mode} />;
  if (!t) return loader;
  const base = process.env.APP_URL ?? "http://localhost:3000";
  const crumbs = breadcrumbJsonLd([{ name: "Главная", path: "/" }, { name: "Каталог документов", path: "/catalog" }, { name: t.title, path: `/c/${t.slug}` }], base);
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdHtml(crumbs) }} />
      {loader}
    </>
  );
}
