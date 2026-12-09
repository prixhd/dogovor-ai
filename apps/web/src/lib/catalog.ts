import { isBuildPhase } from "./buildPhase";
import type { TagTone } from "@/components/ui/Card";

/** Presentation metadata for catalog categories (titles come from the API). */
export const categories: Record<string, { label: string; tone: TagTone }> = {
  labor: { label: "Трудовые", tone: "blue" },
  services: { label: "Услуги", tone: "violet" },
  realty: { label: "Недвижимость", tone: "green" },
  sale: { label: "Купля-продажа", tone: "amber" },
  finance: { label: "Займы", tone: "coral" },
  power: { label: "Доверенности", tone: "gray" },
  gift: { label: "Дарение", tone: "violet" },
  claims: { label: "Претензии", tone: "coral" },
  docs: { label: "Акты и соглашения", tone: "gray" },
  sites: { label: "Для сайтов", tone: "blue" },
};

/** Catalog filter: categories grouped, so a filter is not a chip per document
 *  (design review 09.12). Cards keep their own category tag. */
export const filterGroups: { key: string; label: string; categories: string[] }[] = [
  { key: "labor", label: "Трудовые", categories: ["labor"] },
  { key: "contracts", label: "Договоры", categories: ["services", "sale", "finance", "gift"] },
  { key: "realty", label: "Недвижимость", categories: ["realty"] },
  { key: "power", label: "Доверенности", categories: ["power"] },
  { key: "claims", label: "Претензии и акты", categories: ["claims", "docs"] },
  { key: "sites", label: "Для сайтов", categories: ["sites"] },
];

/** The filter group for ?cat=: a group key, or an old category key from a
 *  link made before the grouping; "" for anything else. */
export function groupOf(cat: string | null): string {
  if (!cat) return "";
  return filterGroups.find((g) => g.key === cat || g.categories.includes(cat))?.key ?? "";
}

export type TemplateSummary = {
  slug: string;
  title: string;
  category: string;
  description: string;
  status: "draft" | "reviewed";
  fieldsCount: number;
  minutes: number;
};

/**
 * Server-side fetch of the catalog for the cached public pages (regenerated
 * every 60 s). The fetch itself is not cached, only the page is: Next keeps
 * only 200 answers in its fetch cache, so a removed item would linger there.
 * At runtime a failure throws, so a failed regeneration keeps the last good
 * page instead of caching an empty catalog. Only `next build`, which runs
 * without the API, gets an empty list; the image dates those build copies in
 * the past so the first request replaces them (apps/web/Dockerfile).
 */
export async function fetchCatalog(): Promise<TemplateSummary[]> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/templates`);
    if (!res.ok) throw new Error(`catalog API: HTTP ${res.status}`);
    return ((await res.json()) as { templates: TemplateSummary[] }).templates;
  } catch (err) {
    if (isBuildPhase()) return [];
    throw err;
  }
}
