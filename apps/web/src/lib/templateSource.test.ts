import { readFileSync } from "node:fs";
import path from "node:path";
import { describe, expect, it } from "vitest";
import { clauseSnippet, conditionSnippet, declaredFields, fieldSnippet, insertAt, joinSource, splitSource } from "./templateSource";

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
