// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { render } from "@testing-library/react";
import { AuroraBackground } from "./AuroraBackground";

describe("AuroraBackground", () => {
  it("is a decorative layer: hidden from assistive tech, no landmark, no clicks", () => {
    const { container } = render(<AuroraBackground />);
    const layer = container.firstElementChild as HTMLElement;
    expect(layer).toHaveAttribute("aria-hidden", "true");
    expect(layer.className).toContain("pointer-events-none");
    // The site layout owns <main>: a second one would break the landmarks.
    expect(container.querySelector("main")).toBeNull();
    expect(layer.querySelector(".aurora")).not.toBeNull();
  });

  it("clips only sideways, so the glow has no walls above or below", () => {
    const { container } = render(<AuroraBackground />);
    const layer = container.firstElementChild as HTMLElement;
    expect(layer.className).toContain("overflow-x-clip");
    expect(layer.className).not.toContain("overflow-hidden");
  });

  it("takes the page tone by default and the ink tone on request", () => {
    const { container, rerender } = render(<AuroraBackground />);
    expect(container.querySelector(".aurora")).toHaveAttribute("data-tone", "page");
    rerender(<AuroraBackground tone="ink" />);
    expect(container.querySelector(".aurora")).toHaveAttribute("data-tone", "ink");
  });

  it("lights the top right corner by default and the top left on request", () => {
    const { container, rerender } = render(<AuroraBackground />);
    expect(container.querySelector(".aurora")).toHaveAttribute("data-corner", "right");
    rerender(<AuroraBackground corner="left" />);
    expect(container.querySelector(".aurora")).toHaveAttribute("data-corner", "left");
  });
});
