import { describe, expect, it } from "vitest";
import { buildLlmsTxt } from "./llmsTxt";

const base = "https://example.ru";
const t = { slug: "zaym", title: "Договор займа", description: "Займ между людьми." };

describe("buildLlmsTxt", () => {
  it("names the site, says it does not replace a lawyer, lists templates from the catalog", () => {
    const txt = buildLlmsTxt({ base, templates: [t], support: false, articles: false, contacts: false });
    expect(txt.startsWith("# договор.ai\n")).toBe(true);
    expect(txt).toContain("не заменяет консультацию юриста");
    expect(txt).toContain("- [Договор займа](https://example.ru/c/zaym): Займ между людьми.");
  });

  it("names only the pages the site shows, like the sitemap", () => {
    const off = buildLlmsTxt({ base, templates: [], support: false, articles: false, contacts: false });
    expect(off).not.toMatch(/\/lawyer|\/court|\/articles|\/contacts|## Шаблоны/);
    const on = buildLlmsTxt({ base, templates: [], support: true, articles: true, contacts: true });
    for (const p of ["/lawyer", "/court", "/articles", "/contacts"]) expect(on).toContain(`${base}${p})`);
  });
});
