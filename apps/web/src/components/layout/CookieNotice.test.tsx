// @vitest-environment jsdom
import { afterEach, describe, expect, it } from "vitest";
import { cleanup, render, screen } from "@testing-library/react";
import { CookieNotice } from "./CookieNotice";

afterEach(() => { cleanup(); localStorage.clear(); });

describe("CookieNotice", () => {
  it("has a short text for a phone and the full one from 640 px", () => {
    render(<CookieNotice />);
    expect(screen.getByText(/Только необходимые cookie/)).toHaveClass("sm:hidden");
    expect(screen.getByText(/чтобы вы оставались в аккаунте/)).toHaveClass("max-sm:hidden");
  });
});
