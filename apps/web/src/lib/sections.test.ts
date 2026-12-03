import { describe, expect, it } from "vitest";
import { aiDraftHref, aiQuestionHref, firstParam, headerNav, isActiveSection, siteSections } from "./sections";

describe("siteSections", () => {
  it("lists the main ways in first (client's edits of 02.12)", () => {
    expect(siteSections.map((s) => [s.href, s.label])).toEqual([
      ["/catalog", "Составить документ"],
      ["/check", "Проверка договора"],
      ["/ai", "ИИ-помощник"],
      ["/calculator", "Калькулятор"],
      ["/tariffs", "Тарифы"],
    ]);
  });
});

describe("aiQuestionHref", () => {
  it("opens the section for an empty question", () => expect(aiQuestionHref("   ")).toBe("/ai"));
  it("passes the question", () => {
    const href = aiQuestionHref("сколько дней отпуска?");
    expect(decodeURIComponent(href.split("q=")[1])).toBe("сколько дней отпуска?");
  });
  it("cuts very long text", () => {
    const href = aiQuestionHref("а".repeat(1500));
    expect(decodeURIComponent(href.split("q=")[1]).length).toBe(1000);
  });
});

describe("firstParam", () => {
  it("takes the first value of a repeated query parameter", () => expect(firstParam(["a", "b"])).toBe("a"));
  it("passes a single value and trims length", () => expect(firstParam("x".repeat(1200)).length).toBe(1000));
  it("handles a missing value", () => expect(firstParam(undefined)).toBe(""));
});

describe("isActiveSection", () => {
  it("matches home exactly", () => {
    expect(isActiveSection("/", "/")).toBe(true);
    expect(isActiveSection("/", "/catalog")).toBe(false);
  });
  it("matches nested paths of other sections", () => expect(isActiveSection("/catalog", "/catalog")).toBe(true));
});

describe("aiDraftHref", () => {
  it("opens the draft mode for an empty query", () => expect(aiDraftHref("  ")).toBe("/ai?mode=draft"));
  it("passes the search text with special characters", () => {
    const href = aiDraftHref(" аренда гаража & бокса #2 ");
    expect(href.startsWith("/ai?mode=draft&q=")).toBe(true);
    expect(new URLSearchParams(href.split("?")[1]).get("q")).toBe("аренда гаража & бокса #2");
  });
  it("cuts very long text", () => {
    const q = new URLSearchParams(aiDraftHref("б".repeat(1500)).split("?")[1]).get("q");
    expect(q?.length).toBe(1000);
  });
});

describe("headerNav", () => {
  it("adds articles and contacts after the main sections when they are on", () => {
    expect(headerNav({ articles: false, contacts: false }).map((s) => s.href)).toEqual(siteSections.map((s) => s.href));
    expect(headerNav({ articles: true, contacts: true }).slice(-2).map((s) => s.label)).toEqual(["Статьи", "Контакты"]);
    expect(headerNav({ articles: true, contacts: false }).at(-1)?.href).toBe("/articles");
  });
});
