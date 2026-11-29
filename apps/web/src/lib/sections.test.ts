import { describe, expect, it } from "vitest";
import { aiQuestionHref, siteSections } from "./sections";

describe("siteSections", () => {
  it("lists the sections from the brief in order", () => {
    expect(siteSections.map((s) => [s.href, s.label])).toEqual([
      ["/catalog", "Шаблоны"],
      ["/ai", "ИИ-помощник"],
      ["/check", "Проверка договоров"],
      ["/tariffs", "Тарифы"],
      ["/calculator", "Калькулятор"],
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
