import { describe, expect, it } from "vitest";
import { blockedFindings, checkFileError, findingToOp, revertOp, severityLabel, type Finding } from "./check";
import { applyOp } from "./edits";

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

describe("applyOp / revertOp", () => {
  it("does not insert the same paragraph twice", () => {
    const op = findingToOp(f({ op: "insert" }), 2)!;
    const e = applyOp(applyOp({}, op), op);
    expect(e.inserted).toHaveLength(1);
  });
  it("undoes each kind of edit", () => {
    for (const kind of ["replace", "insert", "delete"] as const) {
      const op = findingToOp(f({ op: kind }), 0)!;
      const back = revertOp(applyOp({}, op), op);
      expect(back.replaced ?? {}).toEqual({});
      expect(back.inserted ?? []).toEqual([]);
      expect(back.deleted ?? []).toEqual([]);
    }
  });
});

describe("blockedFindings", () => {
  it("blocks other rewrites of a paragraph that is already changed", () => {
    const list = [f({}), f({ op: "delete", text: undefined }), f({ op: "insert" }), f({ block: "b9" })];
    const blocked = blockedFindings(list, { "0": "accepted" });
    expect([...blocked]).toEqual([1]);
  });
  it("blocks nothing while nothing is accepted", () => expect(blockedFindings([f({}), f({})], { "1": "rejected" }).size).toBe(0));
});
