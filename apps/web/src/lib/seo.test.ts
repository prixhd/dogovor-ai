import { describe, expect, it, vi } from "vitest";
import { breadcrumbJsonLd, faqJsonLd, jsonLdHtml, siteJsonLd } from "./seo";

describe("siteJsonLd", () => {
  it("describes only what is true today: the site and its name, no legal details", () => {
    const ld = siteJsonLd("https://example.ru");
    expect(ld["@context"]).toBe("https://schema.org");
    const [site, org] = ld["@graph"];
    expect(site).toEqual({ "@type": "WebSite", "@id": "https://example.ru/#website", name: "договор.ai", url: "https://example.ru/", inLanguage: "ru-RU", publisher: { "@id": "https://example.ru/#org" } });
    expect(org).toEqual({ "@type": "Organization", "@id": "https://example.ru/#org", name: "договор.ai", url: "https://example.ru/", logo: "https://example.ru/apple-icon.png" });
  });
});

describe("breadcrumbJsonLd", () => {
  it("numbers the items and makes the paths absolute", () => {
    const ld = breadcrumbJsonLd([{ name: "Главная", path: "/" }, { name: "Каталог документов", path: "/catalog" }, { name: "Договор займа", path: "/c/zaym" }], "https://example.ru");
    expect(ld["@type"]).toBe("BreadcrumbList");
    expect(ld.itemListElement).toEqual([
      { "@type": "ListItem", position: 1, name: "Главная", item: "https://example.ru/" },
      { "@type": "ListItem", position: 2, name: "Каталог документов", item: "https://example.ru/catalog" },
      { "@type": "ListItem", position: 3, name: "Договор займа", item: "https://example.ru/c/zaym" },
    ]);
  });
});

describe("jsonLdHtml", () => {
  it("escapes < so a title can never close the script tag", () => {
    const html = jsonLdHtml({ name: "</script><script>alert(1)</script>" });
    expect(html).not.toContain("<");
    expect(JSON.parse(html)).toEqual({ name: "</script><script>alert(1)</script>" });
  });
});

// The image build passes APP_URL as an empty build arg when none is given
// (CI's image scan does): empty must mean "not set", or new URL("") breaks the build.
describe("siteUrl", () => {
  it("falls back when APP_URL is empty", async () => {
    vi.stubEnv("APP_URL", "");
    const { siteUrl } = await import("./seo");
    expect(siteUrl()).toBe("http://localhost:3000");
    vi.unstubAllEnvs();
  });
});

describe("faqJsonLd", () => {
  it("repeats the visible questions and answers word for word", () => {
    expect(faqJsonLd([["Это бесплатно?", "Да, шаблоны бесплатные."]])).toEqual({
      "@context": "https://schema.org",
      "@type": "FAQPage",
      mainEntity: [{ "@type": "Question", name: "Это бесплатно?", acceptedAnswer: { "@type": "Answer", text: "Да, шаблоны бесплатные." } }],
    });
  });
});
