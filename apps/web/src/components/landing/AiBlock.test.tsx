// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LinkMock } from "@/test/next";
import { AiBlock } from "./AiBlock";

vi.mock("next/link", () => ({ default: LinkMock }));

// The one dark block of the home page (08-mvp-plan, section 4; design review 09.12).
describe("AiBlock", () => {
  it("is a titled region on the always-dark ink block, with the way to the assistant", () => {
    render(<AiBlock />);
    const block = screen.getByRole("region", { name: "ИИ предлагает, решаете вы" });
    expect(block.querySelector('.aurora[data-tone="ink"]')).not.toBeNull();
    expect(block.className).toContain("--ink-block");
    expect(screen.getByRole("link", { name: "Спросить ИИ" })).toHaveAttribute("href", "/ai");
  });

  it("shows an edit as a before/after pair the user accepts, not a silent change", () => {
    render(<AiBlock />);
    const figure = screen.getByRole("figure", { name: /Пример правки/ });
    expect(figure.querySelector("del")).not.toBeNull();
    expect(figure.querySelector("ins")).not.toBeNull();
  });
});
