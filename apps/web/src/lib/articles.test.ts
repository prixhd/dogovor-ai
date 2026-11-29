import { describe, expect, it } from "vitest";
import { articleJsonLd, slugify, wrapSelection } from "./articles";

describe("wrapSelection", () => {
  const t = "Первая строка\nВторая строка";
  it("makes the selection bold", () => {
    expect(wrapSelection(t, 0, 6, "bold")).toEqual({ text: "**Первая** строка\nВторая строка", start: 2, end: 8 });
  });
  it("turns the current line into a heading or list item", () => {
    expect(wrapSelection(t, 16, 16, "h2").text).toBe("Первая строка\n## Вторая строка");
    expect(wrapSelection(t, 0, t.length, "ul").text).toBe("- Первая строка\n- Вторая строка");
    expect(wrapSelection(t, 0, t.length, "ol").text).toBe("1. Первая строка\n2. Вторая строка");
    expect(wrapSelection(t, 0, 3, "quote").text).toBe("> Первая строка\nВторая строка");
  });
  it("works at the very start of text that begins with a newline", () => {
    expect(wrapSelection("\nтекст", 0, 0, "h2").text).toBe("## \nтекст");
  });
  it("keeps the selected text when inserting an image", () => {
    expect(wrapSelection("до после", 0, 2, "image", "/u.png").text).toBe("до![описание](/u.png) после");
  });
  it("inserts a link and an image", () => {
    expect(wrapSelection("см. тут", 4, 7, "link").text).toBe("см. [тут](https://)");
    expect(wrapSelection("", 0, 0, "image", "/api/uploads/a.png").text).toBe("![описание](/api/uploads/a.png)");
  });
});

describe("slugify", () => {
  it("transliterates Russian titles", () => {
    expect(slugify("Как составить договор аренды?")).toBe("kak-sostavit-dogovor-arendy");
    expect(slugify("  Ёжик и щука — 2026  ")).toBe("ezhik-i-schuka-2026");
    expect(slugify("!!!")).toBe("");
  });
  it("is at most 80 characters", () => expect(slugify("слово ".repeat(40)).length).toBeLessThanOrEqual(80));
  it("cuts one long word instead of returning nothing", () => {
    const s = slugify("а".repeat(100));
    expect(s.length).toBe(80);
    expect(s).toMatch(/^a+$/);
  });
});

describe("articleJsonLd", () => {
  it("describes an Article for search engines", () => {
    const ld = articleJsonLd({ title: "Т", description: "О", cover: "/api/uploads/a.png", publishedAt: "2026-11-29T10:00:00Z", updatedAt: "2026-11-30T10:00:00Z", authorName: "Анна" }, "https://dogovor.ai/articles/t", "https://dogovor.ai");
    expect(ld).toMatchObject({ "@type": "Article", headline: "Т", description: "О", image: ["https://dogovor.ai/api/uploads/a.png"], datePublished: "2026-11-29T10:00:00Z", author: { "@type": "Person", name: "Анна" } });
  });
});
