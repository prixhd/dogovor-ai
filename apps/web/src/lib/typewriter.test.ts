import { describe, expect, it } from "vitest";
import { nextShown } from "./typewriter";

describe("typewriter", () => {
  it("reveals text gradually, at least one character a frame", () => {
    expect(nextShown(0, 100, 16)).toBeGreaterThanOrEqual(1);
    expect(nextShown(0, 100, 16)).toBeLessThan(100);
  });

  it("never goes past the text or backwards", () => {
    expect(nextShown(98, 100, 1000)).toBe(100);
    expect(nextShown(100, 100, 16)).toBe(100);
    expect(nextShown(50, 30, 16)).toBe(30); // the text was replaced by a shorter one
  });

  it("catches up with a long backlog within about a second", () => {
    let shown = 0;
    for (let t = 0; t < 1100; t += 16) shown = nextShown(shown, 2000, 16);
    expect(shown).toBeGreaterThan(1800);
  });

  it("types a short answer at a readable pace (not all at once)", () => {
    let shown = 0;
    for (let t = 0; t < 200; t += 16) shown = nextShown(shown, 300, 16);
    expect(shown).toBeLessThan(300);
  });
});
