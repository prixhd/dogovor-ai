// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { CookieNotice } from "./CookieNotice";

afterEach(() => { cleanup(); localStorage.clear(); document.documentElement.removeAttribute("data-cookie-notice"); });

describe("CookieNotice", () => {
  it("marks the page while shown, so the help button can step aside on a phone", () => {
    render(<CookieNotice />);
    expect(document.documentElement).toHaveAttribute("data-cookie-notice");
    fireEvent.click(screen.getByRole("button", { name: "Понятно" }));
    expect(document.documentElement).not.toHaveAttribute("data-cookie-notice");
  });

  it("has a short text for a phone and the full one from 640 px", () => {
    render(<CookieNotice />);
    expect(screen.getByText(/Только необходимые cookie/)).toHaveClass("sm:hidden");
    expect(screen.getByText(/чтобы вы оставались в аккаунте/)).toHaveClass("max-sm:hidden");
  });
});
