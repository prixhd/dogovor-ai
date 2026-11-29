import { describe, expect, it } from "vitest";
import { docHref, tabFromParams } from "./aiSection";

describe("tabFromParams", () => {
  it("opens drafting from the catalog link", () => expect(tabFromParams("draft", undefined)).toBe("draft"));
  it("opens history", () => expect(tabFromParams(undefined, "history")).toBe("history"));
  it("defaults to questions", () => {
    expect(tabFromParams(undefined, undefined)).toBe("ask");
    expect(tabFromParams("weird", "nope")).toBe("ask");
  });
});

describe("docHref", () => {
  it("opens AI documents on their own page", () => expect(docHref({ id: "1", templateSlug: "" })).toBe("/d/1"));
  it("opens template documents in the constructor", () => expect(docHref({ id: "1", templateSlug: "zaym" })).toBe("/c/zaym?doc=1"));
});
