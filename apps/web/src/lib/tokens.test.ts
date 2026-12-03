import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

// WCAG 2 contrast of the design tokens in globals.css, in both themes, so a
// color change can't quietly drop text below AA (4.5:1 for normal text).
const css = readFileSync(join(__dirname, "../app/globals.css"), "utf8");

function tokens(selector: string): Record<string, string> {
  const block = css.slice(css.indexOf(`${selector} {`)).split("}")[0];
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
  ["accent-ink", "accent"], ["accent-text", "bg"], ["accent-text", "surface"],
  ["ai-ink", "ai-strong"], ["ai-strong", "ai-soft"], ["ai-strong", "surface"],
  ["success-ink", "success"], ["danger-ink", "danger"], ["danger", "bg"], ["danger", "surface"],
];

describe.each([["светлая", ":root"], ["тёмная", '[data-theme="dark"]']])("контраст токенов: %s тема", (_, selector) => {
  const t = { ...tokens(":root"), ...tokens(selector) };
  it.each(pairs)("%s на %s ≥ 4.5:1", (fg, bg) => {
    expect(t[fg], `нет токена --${fg}`).toBeDefined();
    expect(t[bg], `нет токена --${bg}`).toBeDefined();
    expect(contrast(t[fg], t[bg])).toBeGreaterThanOrEqual(4.5);
  });
});
