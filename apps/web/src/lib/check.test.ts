import { describe, expect, it } from "vitest";
import { checkFileError, findingToOp, severityLabel, type Finding } from "./check";

const f = (over: Partial<Finding>): Finding => ({ block: "b3", risk: "р", severity: "high", suggestion: "с", op: "replace", text: "новый текст", ...over });

describe("findingToOp", () => {
  it("replaces the paragraph", () => expect(findingToOp(f({}), 0)).toEqual({ op: "replace", id: "b3", text: "новый текст" }));
  it("inserts a plain paragraph after it", () => expect(findingToOp(f({ op: "insert" }), 4)).toEqual({ op: "insert", id: "chk-4", after: "b3", text: "новый текст", style: "para" }));
  it("deletes it", () => expect(findingToOp(f({ op: "delete", text: undefined }), 1)).toEqual({ op: "delete", id: "b3" }));
  it("has no edit for advice-only findings", () => expect(findingToOp(f({ op: "none" }), 0)).toBeNull());
});

describe("severityLabel", () => {
  it("labels in Russian", () => {
    expect(severityLabel("high")).toBe("Высокий");
    expect(severityLabel("medium")).toBe("Средний");
    expect(severityLabel("low")).toBe("Низкий");
  });
});

describe("checkFileError", () => {
  it("accepts contracts", () => {
    expect(checkFileError({ name: "Договор.DOCX", size: 1000 })).toBeNull();
    expect(checkFileError({ name: "a.pdf", size: 10 * 1024 * 1024 })).toBeNull();
  });
  it("rejects other types and big files", () => {
    expect(checkFileError({ name: "фото.png", size: 10 })).toMatch(/DOCX, PDF и TXT/);
    expect(checkFileError({ name: "a.docx", size: 10 * 1024 * 1024 + 1 })).toMatch(/10 МБ/);
    expect(checkFileError({ name: "a.docx", size: 0 })).toMatch(/пуст/);
  });
});
