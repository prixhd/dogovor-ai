// @vitest-environment jsdom
import { act, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { json, mockFetch } from "@/test/fetch";
import { AuthProvider, useAuth } from "./auth";

const me = { id: "u1", email: "a@b.ru", name: "А", role: "user", emailVerified: true, hasPassword: true };

let refresh: () => Promise<void> = async () => {};
function Who() {
  const a = useAuth();
  refresh = a.refresh;
  return <p>{a.loading ? "…" : (a.user?.email ?? "гость")}</p>;
}

afterEach(() => vi.unstubAllGlobals());

describe("AuthProvider", () => {
  // Review 08.12: a 429 from the per-address limit (or a 5xx, or no network)
  // is not «signed out»: the visitor stays signed in on the page.
  it("keeps the user when a refresh fails", async () => {
    mockFetch(json(200, { user: me }), json(429, { error: "rate_limited", message: "Слишком много запросов" }), new TypeError("network"));
    render(<AuthProvider><Who /></AuthProvider>);
    await waitFor(() => expect(screen.getByText("a@b.ru")).toBeTruthy());
    await act(() => refresh());
    expect(screen.getByText("a@b.ru")).toBeTruthy();
    await act(() => refresh());
    expect(screen.getByText("a@b.ru")).toBeTruthy();
  });

  it("signs out when the server says there is no session", async () => {
    mockFetch(json(200, { user: me }), json(200, { user: null }));
    render(<AuthProvider><Who /></AuthProvider>);
    await waitFor(() => expect(screen.getByText("a@b.ru")).toBeTruthy());
    await act(() => refresh());
    expect(screen.getByText("гость")).toBeTruthy();
  });
});
