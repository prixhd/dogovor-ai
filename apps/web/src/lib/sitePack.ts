/**
 * «Набор для сайта» (client's edits, п. 4): the documents a small website
 * needs, in the order to fill them. The policy joins once its template exists.
 */
export const sitePackSlugs = ["oferta-uslugi", "polzovatelskoe-soglashenie", "politika-pd"] as const;

/** Pack documents present in the catalog, in filling order; others are skipped. */
export function sitePack<T extends { slug: string }>(templates: T[]): T[] {
  const bySlug = new Map(templates.map((t) => [t.slug, t]));
  return sitePackSlugs.flatMap((s) => bySlug.get(s) ?? []);
}
