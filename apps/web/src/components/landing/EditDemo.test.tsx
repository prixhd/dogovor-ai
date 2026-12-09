// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { EditDemo } from "./EditDemo";

describe("EditDemo", () => {
  it("starts with the proposed edit and two real buttons", () => {
    const { container } = render(<EditDemo />);
    expect(container.querySelector("del")).toHaveTextContent("6 месяцев");
    expect(container.querySelector("ins")).toHaveTextContent("3 месяца");
    expect(screen.getByRole("button", { name: "Принять" })).toHaveAttribute("type", "button");
    expect(screen.getByRole("button", { name: "Отклонить" })).toHaveAttribute("type", "button");
  });

  it("accepting leaves the new text, announces it, and can be replayed with focus on «Принять»", async () => {
    const user = userEvent.setup();
    const { container } = render(<EditDemo />);
    await user.click(screen.getByRole("button", { name: "Принять" }));
    expect(container.querySelector("del")).toBeNull();
    expect(container.querySelector("ins")).toBeNull();
    expect(screen.getByText("3 месяца")).toBeInTheDocument();
    expect(screen.getByText("Правка принята: в договоре 3 месяца.")).toBeInTheDocument();
    expect(container.querySelector('[aria-live="polite"]')).toHaveTextContent("Правка принята");

    await user.click(screen.getByRole("button", { name: "Показать ещё раз" }));
    expect(container.querySelector("del")).not.toBeNull();
    expect(container.querySelector("ins")).not.toBeNull();
    await vi_waitFocus();
    expect(screen.getByRole("button", { name: "Принять" })).toHaveFocus();
  });

  it("rejecting keeps the old text and says so", async () => {
    const user = userEvent.setup();
    const { container } = render(<EditDemo />);
    await user.click(screen.getByRole("button", { name: "Отклонить" }));
    expect(container.querySelector("del")).toBeNull();
    expect(screen.getByText(/сроком 6 месяцев/)).toBeInTheDocument();
    expect(screen.getByText("Правка отклонена: текст остался прежним.")).toBeInTheDocument();
  });
});

// Focus moves in the next animation frame.
function vi_waitFocus() {
  return new Promise((resolve) => requestAnimationFrame(() => resolve(null)));
}
