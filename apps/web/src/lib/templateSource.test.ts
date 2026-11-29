import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { addHintToLine, BODY_LINE_OFFSET, HINT_PLACEHOLDER, clauseInsertLine, clauseSnippet, conditionSnippet, declaredFields, fieldSnippet, insertAt, joinSource, nextClauseId, splitSource, toEditorLine } from "./templateSource";

const dir = path.resolve(__dirname, "../../../../templates");
const read = (slug: string) => readFileSync(path.join(dir, `${slug}.yaml`), "utf8");
const slugs = ["trudovoy-dogovor", "okazanie-uslug", "arenda-zhilya", "kuplya-prodazha", "zaym", "doverennost"];

describe("splitSource", () => {
  it("moves description keys into meta and keeps the rest", () => {
    const { meta, body } = splitSource(read("zaym"));
    expect(meta.title).toBe("Договор займа с распиской");
    expect(meta.slug).toBe("zaym");
    expect(meta.keywords).toContain("расписка");
    expect(meta.minutes).toBe(5);
    expect(body.startsWith("roles:")).toBe(true);
    expect(body).toContain("\nbody:");
    expect(body).not.toMatch(/^(title|status|version):/m);
  });

  it("keeps a multi-line description whole", () => {
    const src = 'slug: x\ndescription: >-\n  first line\n  second line\ntitle: T\nroles: []\n';
    expect(splitSource(src).meta.description).toBe("first line second line");
  });

  it.each(slugs)("round-trips %s", (slug) => {
    const first = splitSource(read(slug));
    const again = splitSource(joinSource(first.meta, first.body));
    expect(again.meta).toEqual(first.meta);
    expect(again.body).toBe(first.body);
  });
});

describe("helpers", () => {
  it("inserts at a position and moves the cursor", () => expect(insertAt("ab", 1, "X")).toEqual({ text: "aXb", cursor: 2 }));
  it("builds snippets", () => {
    expect(fieldSnippet("amount")).toBe("{{amount}}");
    expect(conditionSnippet("pets")).toBe("{{#if pets}}текст{{/if}}");
    expect(clauseSnippet(3)).toBe('  - { id: clause-3, style: clause, text: "Текст нового пункта" }');
  });
  it("lists declared fields only from steps", () => {
    const f = declaredFields(splitSource(read("zaym")).body);
    expect(f).toContain("lender.name");
    expect(f).toContain("amount");
    expect(f).not.toContain("title");
  });
});

describe("BODY_LINE_OFFSET", () => {
  it("is the number of lines joinSource puts before the template text", () => {
    const { meta, body } = splitSource(read("zaym"));
    const joined = joinSource(meta, body).split("\n");
    expect(joined[BODY_LINE_OFFSET]).toBe(body.split("\n")[0]);
    expect(toEditorLine(BODY_LINE_OFFSET + 3)).toBe(3);
    expect(toEditorLine(2)).toBe(0);
  });
});

describe("splitSource keeps comments and survives a broken description", () => {
  it("keeps comment lines that sit between description keys", () => {
    const src = "slug: x\n# заметка юриста\ntitle: T\nroles: []\n";
    const { meta, body } = splitSource(src);
    expect(meta.title).toBe("T");
    expect(body).toContain("# заметка юриста");
  });
  it("loses nothing when the description does not parse", () => {
    const src = 'slug: x\ntitle: "unclosed\nroles: []\n';
    const r = splitSource(src);
    expect(r.metaError).toBeTruthy();
    expect(r.body).toContain('title: "unclosed');
    expect(r.body).toContain("slug: x");
  });
});

describe("clause insertion", () => {
  const body = 'roles:\n  - { id: a, label: A, kinds: [person] }\nsteps: []\nbody:\n  - { id: clause-3, style: clause, text: "x" }\n  - { id: p, style: para, text: "y" }\n';
  it("numbers the new clause after the highest existing one", () => expect(nextClauseId(body)).toBe("clause-4"));
  it("inserts after the cursor line inside body", () => expect(clauseInsertLine(body, 5)).toBe(5));
  it("inserts at the end when the cursor is in roles or steps", () => expect(clauseInsertLine(body, 2)).toBe(body.split("\n").length - 1));
});

describe("addHintToLine", () => {
  it("adds a hint to a body item", () =>
    expect(addHintToLine('  - { id: a, style: clause, text: "x" }')).toBe('  - { id: a, style: clause, text: "x", hint: "Пояснение для пользователя" }'));
  it("keeps a trailing comment", () =>
    expect(addHintToLine('  - { id: a, style: clause, text: "x" }  # заметка')).toBe('  - { id: a, style: clause, text: "x", hint: "Пояснение для пользователя" }  # заметка'));
  it("refuses lines that already have a hint or are not body items", () => {
    expect(addHintToLine('  - { id: a, style: clause, text: "x", hint: "y" }')).toBeNull();
    expect(addHintToLine("  - { id: lender, label: Займодавец, kinds: [person] }")).toBeNull();
    expect(addHintToLine('      - { id: amount, label: "Сумма", type: money }')).toBeNull();
    expect(addHintToLine("body:")).toBeNull();
  });
  it("handles quoted text with braces, hashes and the word hint", () => {
    const line = '  - { id: a, style: clause, text: "см. {x} # и hint: тут" } # c';
    expect(addHintToLine(line)).toBe('  - { id: a, style: clause, text: "см. {x} # и hint: тут", hint: "Пояснение для пользователя" } # c');
  });
  it("accepts a quoted style key", () =>
    expect(addHintToLine('  - { id: a, "style": clause, text: x }')).toBe('  - { id: a, "style": clause, text: x, hint: "Пояснение для пользователя" }'));
  it("refuses broken lines and block-style items", () => {
    expect(addHintToLine('  - { id: a, style: clause, text: "x }')).toBeNull();
    expect(addHintToLine("  - id: a")).toBeNull();
  });
  it("exports the placeholder so the editor can select it", () =>
    expect(addHintToLine('  - { id: a, style: clause }')).toContain(`"${HINT_PLACEHOLDER}"`));
});
