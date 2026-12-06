/**
 * Money as people type it, read the same way as the Go API's parseRub:
 * surrounding whitespace is dropped; inside, only a space, a no-break space
 * (U+00A0) and a narrow no-break space (U+202F) group digits; a comma or a
 * dot starts at most two decimals. No signs, exponents or hex («1e6»,
 * «0x10» are not sums).
 */
export const GROUP_SEPARATORS = /[ \u00a0\u202f]/g;

const SUM = /^\d{1,13}(\.\d{1,2})?$/;

/** «150 000,50» → 150000.5; null when the text is not a plain sum. */
export function parseRubles(raw: string): number | null {
  const s = raw.trim().replace(GROUP_SEPARATORS, "").replace(",", ".");
  return SUM.test(s) ? Number(s) : null;
}
