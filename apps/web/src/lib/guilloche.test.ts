import { describe, expect, it } from "vitest";
import { guillocheSvg } from "./guilloche";

describe("guillocheSvg", () => {
  it("is one standalone SVG with all 36 rings and both frame circles", () => {
    const svg = guillocheSvg();
    expect(svg.startsWith('<svg xmlns="http://www.w3.org/2000/svg"')).toBe(true);
    expect(svg.match(/<path /g)).toHaveLength(36);
    expect(svg.match(/<circle /g)).toHaveLength(2);
    expect(svg.length).toBeLessThan(200_000);
  });
});
