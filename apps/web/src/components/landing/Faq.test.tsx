// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LinkMock } from "@/test/next";
import { Faq } from "./Faq";

vi.mock("next/link", () => ({ default: LinkMock }));

const four = [["В1", "О1"], ["В2", "О2"], ["В3", "О3"], ["В4", "О4"]] as const;

// FAQ block on the home page and on «Тарифы» (owner, 08.12).
describe("Faq", () => {
  it("home: no second heading under the section title and no all-caps count (design review 09.12)", () => {
    const { container } = render(<Faq items={[...four, ["В5", "О5"]]} title={null} />);
    expect(screen.queryByRole("heading")).toBeNull();
    expect(container.querySelector(".uppercase")).toBeNull();
    expect(screen.getByRole("link", { name: /Спросить ИИ/ })).toHaveAttribute("href", "/ai");
  });

  it("tariffs: its own title as the page's h2, 4 → «вопроса»", () => {
    render(<Faq items={four} level={2} title="Про лимиты и тарифы" text="Коротко." />);
    expect(screen.getByRole("heading", { level: 2, name: "Про лимиты и тарифы" })).toBeInTheDocument();
    expect(screen.getByText("Коротко.")).toBeInTheDocument();
  });

  it("carries the survey crosses of the feature cards at two corners", () => {
    const { container } = render(<Faq items={four} />);
    expect(container.querySelectorAll("[data-slot=cross]")).toHaveLength(2);
  });
});
