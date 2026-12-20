import type { Metadata } from "next";
import { notFound } from "next/navigation";
import type { Mode } from "@/components/constructor/Constructor";
import { ConstructorLoader } from "@/components/constructor/ConstructorLoader";
import { TemplateAbout } from "@/components/constructor/TemplateAbout";
import { SHARE_IMAGE, breadcrumbJsonLd, jsonLdHtml, siteUrl } from "@/lib/seo";
import { fetchPublishedTemplate as fetchTemplate } from "@/lib/templateFetch";
import { supportEnabled } from "@/lib/supportConfig";

type Props = { params: Promise<{ slug: string }>; searchParams: Promise<{ doc?: string; mode?: string; version?: string; from?: string }> };

const docIdOf = (doc?: string) => (doc && /^[0-9a-f-]{36}$/.test(doc) ? doc : null);
const versionOf = (value?: string) => typeof value === "string" && /^[1-9]\d{0,8}$/.test(value) ? Number(value) : undefined;

export async function generateMetadata({ params, searchParams }: Props): Promise<Metadata> {
  // React keys the request cache by argument count as well as value.
  const t = await fetchTemplate((await params).slug, undefined);
  if (!t) {
    // Browsers get metadata streamed separately from the page, so the page's
    // notFound() alone would leave «Документ» in the tab of the 404.
    if (!docIdOf((await searchParams).doc)) notFound();
    return { title: "Документ", robots: { index: false } };
  }
  return {
    title: `${t.title}: заполнить онлайн`,
    description: t.description,
    alternates: { canonical: `/c/${t.slug}` },
    openGraph: { title: `${t.title}: образец и конструктор`, description: t.description, type: "website", images: [SHARE_IMAGE] },
  };
}

export default async function ConstructorPage({ params, searchParams }: Props) {
  const [{ slug }, sp] = await Promise.all([params, searchParams]);
  const docId = docIdOf(sp.doc);
  const version = docId ? undefined : versionOf(sp.version);
  const [t, lawyerChat] = await Promise.all([fetchTemplate(slug, version), supportEnabled()]);
  // A saved document can still open after its template was unpublished:
  // the loader fetches the document's own version.
  // No loading.tsx for this route on purpose: a streamed page has sent its 200
  // before this line runs, and an unknown template must answer a real 404.
  if (!t && !docId) notFound();
  const mode: Mode = sp.mode === "cards" || sp.mode === "ai" ? sp.mode : "form";
  const loader = <ConstructorLoader key={docId ?? `new-${t?.version}`} template={t} slug={slug} docId={docId} initialMode={mode} fromAI={sp.from === "ai"} lawyerChat={lawyerChat} />;
  if (!t) return loader;
  // The trail the toolbar shows: the «back to catalog» link, then the template.
  const crumbs = breadcrumbJsonLd([{ name: "Каталог документов", path: "/catalog" }, { name: t.title, path: `/c/${t.slug}` }], siteUrl());
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdHtml(crumbs) }} />
      {loader}
      <TemplateAbout t={t} />
    </>
  );
}
