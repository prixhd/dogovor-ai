// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { render, screen, within } from "@testing-library/react";
import { Footer } from "./Footer";

afterEach(() => vi.unstubAllEnvs());

describe("Footer", () => {
  it("lists the contacts as plain text, with no copy buttons and no links", () => {
    vi.stubEnv("CONTACT_PHONE", "+7 900 000-00-00");
    vi.stubEnv("CONTACT_TELEGRAM", "@dogovor_ai");
    render(<Footer />);
    const block = screen.getByRole("region", { name: "Контакты" });
    expect(within(block).getByText("+7 900 000-00-00")).toBeInTheDocument();
    expect(within(block).getByText("@dogovor_ai")).toBeInTheDocument();
    // The words stay for screen readers; sighted users see an icon per contact.
    expect(within(block).getByText("Телефон")).toHaveClass("sr-only");
    expect(within(block).getByText("Telegram")).toHaveClass("sr-only");
    expect(block.querySelectorAll("svg")).toHaveLength(2);
    expect(within(block).queryByRole("link")).toBeNull();
    expect(screen.queryByRole("button", { name: /Копировать/ })).toBeNull();
  });

  it("shows the big wordmark only to sighted users, and collects nothing", () => {
    const { container } = render(<Footer />);
    const mark = container.querySelector("[data-slot=footer-wordmark]");
    expect(mark).not.toBeNull();
    expect(mark).toHaveAttribute("aria-hidden", "true");
    // No newsletter form or inputs: the footer must not collect personal data.
    expect(container.querySelector("form, input")).toBeNull();
  });

  it("keeps the site documents and the requisites table", () => {
    render(<Footer />);
    expect(screen.getByRole("link", { name: "Пользовательское соглашение" })).toHaveAttribute("href", "/legal/terms");
    expect(screen.getByRole("link", { name: "Политика обработки персональных данных" })).toHaveAttribute("href", "/legal/privacy");
    expect(screen.getByRole("region", { name: "Юридическая информация" })).toBeInTheDocument();
  });

  it("has no contacts block until contacts are set", () => {
    vi.stubEnv("CONTACT_PHONE", "");
    vi.stubEnv("CONTACT_TELEGRAM", "");
    vi.stubEnv("CONTACT_EMAIL", "");
    render(<Footer />);
    expect(screen.queryByRole("region", { name: "Контакты" })).toBeNull();
  });
});
