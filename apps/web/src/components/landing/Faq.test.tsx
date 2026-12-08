// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { LinkMock } from "@/test/next";
import { Faq } from "./Faq";

vi.mock("next/link", () => ({ default: LinkMock }));

const four = [["В1", "О1"], ["В2", "О2"], ["В3", "О3"], ["В4", "О4"]] as const;

// FAQ block on the home page and on «Тарифы» (owner, 08.12).
describe("Faq", () => {
  it("home: a sub-heading under the section title, the count in words", () => {
    render(<Faq items={[...four, ["В5", "О5"]]} />);
    expect(screen.getByRole("heading", { level: 3, name: "Что спрашивают чаще всего" })).toBeInTheDocument();
    expect(screen.getByText("5 частых вопросов")).toBeInTheDocument();
  });

  it("tariffs: its own title as the page's h2, 4 → «вопроса»", () => {
    render(<Faq items={four} level={2} title="Про лимиты и тарифы" text="Коротко." />);
    expect(screen.getByRole("heading", { level: 2, name: "Про лимиты и тарифы" })).toBeInTheDocument();
    expect(screen.getByText("4 частых вопроса")).toBeInTheDocument();
    expect(screen.getByText("Коротко.")).toBeInTheDocument();
  });

  it("carries the survey crosses of the feature cards at two corners", () => {
    const { container } = render(<Faq items={four} />);
    expect(container.querySelectorAll("[data-slot=cross]")).toHaveLength(2);
  });
});
