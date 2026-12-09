// @vitest-environment jsdom
import { describe, expect, it } from "vitest";
import { render, screen } from "@testing-library/react";
import { CopyBlock } from "./CopyBlock";

describe("CopyBlock", () => {
  it("with an icon, keeps the label for screen readers only", () => {
    const { container } = render(<CopyBlock label="Телефон" value="+7 900 000-00-00" icon={<svg data-testid="ic" aria-hidden="true" />} />);
    expect(screen.getByTestId("ic")).toBeInTheDocument();
    expect(screen.getByText("Телефон")).toHaveClass("sr-only");
    expect(screen.getByText("+7 900 000-00-00")).toBeInTheDocument();
    expect(container.querySelectorAll("button")).toHaveLength(1);
  });

  it("without an icon, shows the label as visible text", () => {
    render(<CopyBlock label="Почта" value="help@example.ru" />);
    expect(screen.getByText("Почта")).not.toHaveClass("sr-only");
  });
});
