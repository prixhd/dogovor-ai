import { describe, expect, it } from "vitest";
import { categories } from "./catalog";
import { sitePack, sitePackSlugs } from "./sitePack";

const t = (slug: string, category = "sites") => ({ slug, category, title: slug });

describe("site documents", () => {
  it("has its own catalog category «Для сайтов»", () => {
    expect(categories.sites?.label).toBe("Для сайтов");
  });

  // The pack lists documents in filling order: offer → agreement → policy →
  // consent (the consent links to the policy, so it comes after it).
  it("lists the pack in filling order", () => {
    expect([...sitePackSlugs]).toEqual(["oferta-uslugi", "polzovatelskoe-soglashenie", "politika-pd", "soglasie-pd"]);
    const got = sitePack([t("polzovatelskoe-soglashenie"), t("zaym", "finance"), t("oferta-uslugi")]);
    expect(got.map((x) => x.slug)).toEqual(["oferta-uslugi", "polzovatelskoe-soglashenie"]);
  });

  // A document that is not in the catalog yet (the policy) or was unpublished
  // must not get a link: the block shows only what exists.
  it("skips documents missing from the catalog", () => {
    expect(sitePack([t("polzovatelskoe-soglashenie")]).map((x) => x.slug)).toEqual(["polzovatelskoe-soglashenie"]);
    expect(sitePack([t("zaym", "finance")])).toEqual([]);
  });
});
