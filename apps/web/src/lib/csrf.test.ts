// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from "vitest";
import { csrfToken } from "./api";

function clear() {
  for (const n of ["csrf_token", "__Host-csrf_token"]) document.cookie = `${n}=; max-age=0; path=/`;
}
afterEach(clear);

describe("csrfToken", () => {
  it("reads the plain cookie (local dev)", () => {
    document.cookie = "csrf_token=plain%20one; path=/";
    expect(csrfToken()).toBe("plain one");
  });
  it("prefers the __Host- cookie over a plain one", () => {
    // jsdom runs on plain HTTP and rejects __Host- cookies, so fake the header.
    const spy = vi.spyOn(document, "cookie", "get").mockReturnValue("csrf_token=plain; __Host-csrf_token=host");
    expect(csrfToken()).toBe("host");
    spy.mockReturnValue("__Host-csrf_token=host; csrf_token=plain");
    expect(csrfToken()).toBe("host");
    spy.mockRestore();
  });
  it("is empty without a cookie", () => {
    expect(csrfToken()).toBe("");
  });
});
