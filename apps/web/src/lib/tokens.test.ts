import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// WCAG 2 contrast of the design tokens in globals.css, in both themes, so a
// color change can't quietly drop text below AA (4.5:1 for normal text).
const css = readFileSync(join(__dirname, "../app/globals.css"), "utf8");

function tokens(selector: string): Record<string, string> {
  const at = css.indexOf(`${selector} {`);
  if (at < 0) throw new Error(`globals.css: no ${selector} block`);
  const block = css.slice(at).split("}")[0];
  return Object.fromEntries([...block.matchAll(/--([a-z0-9-]+):\s*(#[0-9a-f]{6})/gi)].map((m) => [m[1], m[2].toLowerCase()]));
}

const luminance = (hex: string) => {
  const [r, g, b] = [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16) / 255).map((c) => (c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4));
  return 0.2126 * r + 0.7152 * g + 0.0722 * b;
};
const contrast = (a: string, b: string) => {
  const [hi, lo] = [luminance(a), luminance(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};

// [text, background]: every pair the components use for text.
const pairs: [string, string][] = [
  ["text", "bg"], ["text", "surface"], ["text-2", "bg"], ["text-2", "surface"],
  ["text-2", "surface-2"],
  ["accent-text", "bg"], ["accent-text", "surface"], ["accent-text", "surface-2"],
  ["ai-ink", "ai-strong"], ["ai-strong", "ai-soft"], ["ai-strong", "surface"],
  ["success-ink", "success"], ["danger-ink", "danger"], ["danger", "bg"], ["danger", "surface"], ["danger", "surface-2"],
  ...(["coral", "blue", "green", "amber", "violet"].map((c) => [`tag-${c}-fg`, `tag-${c}`]) as [string, string][]),
];

// Text on the coral fill. Owner's decision 05.12: white in the light theme
// (as the design had it), although white on the coral is ~3.3:1 — AA only
// for large or bold text. The dark theme keeps dark ink at 4.5:1.
const accentPairs: [string, string][] = [["accent-ink", "accent"], ["accent-ink", "accent-hover"]];

// Non-text: form field borders against the page and the field (WCAG 1.4.11, 3:1).
const borders: [string, string][] = [["line-strong", "bg"], ["line-strong", "surface"]];

describe.each([["светлая", ":root"], ["тёмная", '[data-theme="dark"]']])("контраст токенов: %s тема", (_, selector) => {
  const own = tokens(selector);
  const t = { ...tokens(":root"), ...own };
  it("блок темы найден и задаёт цвета", () => expect(Object.keys(own).length).toBeGreaterThan(10));
  it.each(pairs)("%s на %s ≥ 4.5:1", (fg, bg) => {
    expect(t[fg], `нет токена --${fg}`).toBeDefined();
    expect(t[bg], `нет токена --${bg}`).toBeDefined();
    expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(4.5);
  });
  it.each(accentPairs)("%s на %s: светлая ≥ 3:1, тёмная ≥ 4.5:1", (fg, bg) => {
    expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(selector === ":root" ? 3 : 4.5);
  });
  it.each(borders)("рамка %s на %s ≥ 3:1", (fg, bg) => expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(3));
});

describe("текст на коралловом в светлой теме", () => {
  it("белый (решение владельца 05.12)", () => expect(tokens(":root")["accent-ink"]).toBe("#ffffff"));
});
