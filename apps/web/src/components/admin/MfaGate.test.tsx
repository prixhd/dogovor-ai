// @vitest-environment jsdom
import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { LinkMock } from "@/test/next";

vi.mock("next/link", () => ({ default: LinkMock }));
const api = vi.fn();
vi.mock("@/lib/api", () => ({
  api: (...a: unknown[]) => api(...a),
  ApiError: class ApiError extends Error {
    code?: string;
  },
}));

// The QR library fails to load (stale or blocked chunk, 09.12): the page must survive.
vi.mock("qrcode", () => {
  throw new TypeError("Cannot read properties of undefined (reading 'split')");
});

import { MfaGate, RESEND_AFTER } from "./MfaGate";

const gate = () => render(<MfaGate enrolled={false} email="staff@example.ru" onDone={() => {}} onStale={() => {}} />);
const click = async (name: string) => {
  await act(async () => {
    fireEvent.click(screen.getByRole("button", { name }));
  });
};

// Enrolment opens only by the emailed link; the email may be sent again
// after a minute (owner 09.12), and the server limit still applies.
describe("MfaGate enrolment link", () => {
  beforeEach(() => {
    vi.useFakeTimers({ shouldAdvanceTime: false });
    api.mockReset();
  });
  afterEach(() => vi.useRealTimers());

  it("counts down a minute after sending, then offers to send again", async () => {
    api.mockResolvedValue(undefined);
    gate();
    await click("Отправить ссылку на почту");
    expect(api).toHaveBeenCalledWith("/auth/mfa/link", { method: "POST" });
    expect(screen.getByRole("status")).toHaveTextContent("staff@example.ru");
    expect(screen.getByText(`Отправить ещё раз можно через ${RESEND_AFTER} с`)).toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Отправить ещё раз" })).toBeNull();

    act(() => vi.advanceTimersByTime((RESEND_AFTER - 1) * 1000));
    expect(screen.getByText("Отправить ещё раз можно через 1 с")).toBeInTheDocument();

    act(() => vi.advanceTimersByTime(1000));
    await click("Отправить ещё раз");
    expect(api).toHaveBeenCalledTimes(2);
    expect(screen.getByText(`Отправить ещё раз можно через ${RESEND_AFTER} с`)).toBeInTheDocument();
  });

  it("shows the server's limit message when resending too often", async () => {
    api.mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error("Слишком много запросов. Попробуйте позже."));
    gate();
    await click("Отправить ссылку на почту");
    act(() => vi.advanceTimersByTime(RESEND_AFTER * 1000));
    await click("Отправить ещё раз");
    expect(screen.getByRole("alert")).toHaveTextContent("Слишком много запросов");
  });
});

describe("MfaGate enrolment QR", () => {
  beforeEach(() => api.mockReset());

  it("keeps the setup step when the QR library fails, with the key to type in", async () => {
    window.history.replaceState(null, "", "/admin?token=t");
    api.mockResolvedValue({ secret: "JBSWY3DPEHPK3PXP", url: "otpauth://totp/x?secret=JBSWY3DPEHPK3PXP" });
    gate();
    await click("Подключить");
    expect(await screen.findByText(/QR-код не загрузился/)).toBeInTheDocument();
    expect(screen.getByRole("heading", { name: "Отсканируйте QR-код" })).toBeInTheDocument();
    expect(screen.getByTestId("mfa-secret")).toHaveTextContent("JBSWY3DPEHPK3PXP");
  });
});
