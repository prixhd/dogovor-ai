import { describe, expect, it } from "vitest";
import { docHref, tabFromParams, tabQuery, taskExamples } from "./aiSection";

describe("tabFromParams", () => {
  it("opens drafting from the catalog link", () => expect(tabFromParams("draft", undefined)).toBe("draft"));
  it("opens history", () => expect(tabFromParams(undefined, "history")).toBe("history"));
  it("defaults to questions", () => {
    expect(tabFromParams(undefined, undefined)).toBe("ask");
    expect(tabFromParams("weird", "nope")).toBe("ask");
  });
});

describe("tabQuery", () => {
  it("round-trips with tabFromParams", () => {
    expect(tabQuery("draft")).toBe("mode=draft");
    expect(tabQuery("history")).toBe("tab=history");
    expect(tabQuery("ask")).toBe("");
    expect(tabQuery("ask", "a b")).toBe("c=a%20b");
  });
});

describe("docHref", () => {
  it("opens AI documents on their own page", () => expect(docHref({ id: "1", templateSlug: "" })).toBe("/d/1"));
  it("opens template documents in the constructor", () => expect(docHref({ id: "1", templateSlug: "zaym" })).toBe("/c/zaym?doc=1"));
  it("opens contract checks on the result page", () => {
    expect(docHref({ id: "1", templateSlug: "", category: "check" })).toBe("/check/1");
    expect(docHref({ id: "1", templateSlug: "", checkFindings: [] })).toBe("/check/1");
  });
});

// Client's answer of 04.12: no questions about norms on the site. The chat's
// examples describe tasks (what document, what for), not questions of law.
describe("taskExamples", () => {
  it("describe tasks, not questions about norms", () => {
    expect(taskExamples).toHaveLength(3);
    for (const e of taskExamples) {
      expect(e.trim().endsWith("?")).toBe(false);
      expect(e.toLowerCase()).not.toMatch(/стать|норм|по закону/);
    }
  });
});
