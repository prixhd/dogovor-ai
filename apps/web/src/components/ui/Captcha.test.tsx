// @vitest-environment jsdom
import { act, render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const captcha = vi.hoisted(() => ({ key: vi.fn<() => Promise<string>>(), load: vi.fn() }));
vi.mock("@/lib/captcha", () => ({ captchaKey: captcha.key, loadCaptcha: captcha.load }));

import { captchaBlockedText, useCaptcha } from "./Captcha";

let reset: () => void = () => {};
function Form() {
  const c = useCaptcha();
  reset = c.reset;
  return <form>{c.widget}<output>{c.token || "нет токена"}</output></form>;
}

beforeEach(() => {
  captcha.key.mockReset();
  captcha.load.mockReset();
});

describe("useCaptcha", () => {
  it("shows nothing while the captcha is off", async () => {
    captcha.key.mockResolvedValue("");
    render(<Form />);
    await waitFor(() => expect(captcha.key).toHaveBeenCalled());
    expect(captcha.load).not.toHaveBeenCalled();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("renders the widget and passes its token", async () => {
    captcha.key.mockResolvedValue("site-key");
    captcha.load.mockResolvedValue({ render: (_el: HTMLElement, o: { callback: (t: string) => void }) => (o.callback("tok"), 1), reset: vi.fn(), destroy: vi.fn() });
    render(<Form />);
    await waitFor(() => expect(screen.getByText("tok")).toBeTruthy());
  });

  // Review 08.12: a blocked script left the form with nothing to confirm.
  it("says so when the script is blocked, and tries again after a failed submit", async () => {
    captcha.key.mockResolvedValue("site-key");
    captcha.load.mockRejectedValueOnce(new Error("blocked")).mockResolvedValue({ render: () => 1, reset: vi.fn(), destroy: vi.fn() });
    render(<Form />);
    await waitFor(() => expect(screen.getByRole("alert").textContent).toBe(captchaBlockedText));
    act(() => reset());
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
    expect(captcha.load).toHaveBeenCalledTimes(2);
  });

  it("asks for the config again when it failed", async () => {
    captcha.key.mockResolvedValueOnce("").mockResolvedValue("site-key");
    captcha.load.mockResolvedValue({ render: () => 1, reset: vi.fn(), destroy: vi.fn() });
    render(<Form />);
    await waitFor(() => expect(captcha.key).toHaveBeenCalledTimes(1));
    act(() => reset());
    await waitFor(() => expect(captcha.load).toHaveBeenCalled());
  });
});
