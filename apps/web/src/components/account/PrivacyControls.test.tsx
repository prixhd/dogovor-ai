// @vitest-environment jsdom
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { json, mockFetch, sentBody } from "@/test/fetch";
import { DeleteDocuments } from "./DeleteDocuments";
import { PrivacyControls } from "./PrivacyControls";
import { GuestErase } from "../support/GuestErase";

vi.mock("@/components/ui/Captcha", () => ({ useCaptcha: () => ({ token: "", widget: null }) }));

it("disables new history without deleting old conversations", async () => {
  const calls = mockFetch(json(200, { historyDays: 90, sessions: [] }), new Response(null, { status: 204 }));
  render(<PrivacyControls />);
  fireEvent.change(await screen.findByLabelText("Хранить историю ИИ"), { target: { value: "0" } });
  fireEvent.click(screen.getByText("Сохранить срок"));
  await waitFor(() => expect(calls).toHaveBeenCalledTimes(2));
  expect(sentBody(calls, 1)).toEqual({ historyDays: 0 });
  expect(calls.mock.calls[1][1]?.method).toBe("PATCH");
});

it("requires the emailed token before guest erasure", async () => {
  const calls = mockFetch(new Response(null, { status: 204 }));
  render(<GuestErase />);
  fireEvent.change(screen.getByLabelText("Почта гостя"), { target: { value: "test@example.test" } });
  fireEvent.click(screen.getByText("Получить код"));
  fireEvent.change(await screen.findByLabelText("Код из письма"), { target: { value: "abc123" } });
  expect(calls).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByText("Удалить все гостевые обращения"));
  await screen.findByText("Гостевые обращения удалены.");
  expect(sentBody(calls, 1)).toEqual({ token: "abc123" });
});

it("requires explicit consent to erase linked requests", async () => {
  mockFetch(json(200, { requests: 1 }));
  const remove = vi.fn();
  render(<DeleteDocuments ids={["id"]} onClose={vi.fn()} onDelete={remove} />);
  const linked = await screen.findByRole("checkbox");
  expect(linked).not.toBeChecked();
  fireEvent.click(linked);
  fireEvent.click(screen.getByText("Удалить"));
  expect(remove).toHaveBeenCalledWith(["id"], true);
});

it("blocks deletion when lookup fails", async () => {
  mockFetch(json(503, {}));
  render(<DeleteDocuments ids={["id"]} onClose={vi.fn()} onDelete={vi.fn()} />);
  await screen.findByRole("alert");
  expect(screen.getByText("Удалить")).toBeDisabled();
});

it("reports partial success when local removal fails", async () => {
  mockFetch(json(200, { historyDays: 90, sessions: [] }), new Response(null, { status: 204 }));
  vi.stubGlobal("confirm", () => true);
  localStorage.setItem("draft:nda", "{}");
  const remove = vi.spyOn(Storage.prototype, "removeItem").mockImplementation(() => { throw new Error("blocked"); });
  try {
    render(<PrivacyControls />);
    fireEvent.click(await screen.findByText("Очистить черновики"));
    expect(await screen.findByRole("alert")).toHaveTextContent("в браузере");
    expect(screen.queryByText(/Очистка выполнена/)).toBeNull();
  } finally {
    remove.mockRestore();
    localStorage.clear();
  }
});
