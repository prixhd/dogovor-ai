// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LinkMock } from "@/test/next";
import { AiBlock } from "./AiBlock";

vi.mock("next/link", () => ({ default: LinkMock }));

// The one dark block of the home page (08-mvp-plan, section 4; design review 09.12).
describe("AiBlock", () => {
  it("is a titled region with a contained dark panel (aurora clipped inside), with the way to the assistant", () => {
    render(<AiBlock />);
    const block = screen.getByRole("region", { name: "ИИ предлагает, решаете вы" });
    expect(block.className).not.toContain("linear-gradient");
    const panel = block.querySelector(".bg-ink-block");
    expect(panel).not.toBeNull();
    expect(panel!.className).toContain("overflow-hidden");
    expect(panel!.className).toContain("rounded-");
    const aurora = block.querySelector('.aurora[data-tone="ink"]');
    expect(aurora).not.toBeNull();
    expect(panel!.contains(aurora)).toBe(true);
    expect(screen.getByRole("link", { name: "Спросить ИИ" })).toHaveAttribute("href", "/ai");
  });

  it("shows an edit as a before/after pair the user accepts, not a silent change", () => {
    render(<AiBlock />);
    const figure = screen.getByRole("figure", { name: /Пример правки/ });
    expect(figure.querySelector("del")).not.toBeNull();
    expect(figure.querySelector("ins")).not.toBeNull();
  });
});
