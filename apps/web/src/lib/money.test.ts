import { describe, expect, it } from "vitest";
import { parseRubles } from "./money";

describe("parseRubles", () => {
  it.each([
    ["150000", 150000],
    ["150 000", 150000],
    ["150\u00a0000", 150000],
    ["150\u202f000", 150000],
    [" 150 000,50 ", 150000.5],
    ["1234.5", 1234.5],
    ["0,01", 0.01],
    ["0", 0],
    ["9999999999999", 9999999999999], // 13 digits, the server's limit
  ])("%j → %d", (raw, want) => {
    expect(parseRubles(raw)).toBe(want);
  });

  it.each(["", "   ", "1e6", "0x10", "-5", "+5", "1,001", "1,000,5", "1\t000", "1\n000", "abc", "١٢٣", "Infinity", "12345678901234", "1 000 ₽"])("%j is not a sum", (raw) => {
    expect(parseRubles(raw)).toBeNull();
  });
});
