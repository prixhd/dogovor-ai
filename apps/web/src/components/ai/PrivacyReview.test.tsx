// @vitest-environment jsdom
import { act, fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { PrivacyReview } from "./PrivacyReview";
import { requestPrivacyReview } from "@/lib/privacyReview";
vi.mock("next/navigation", () => ({ usePathname: () => "/ai" }));
const preview = { privacyPreview: true as const, parts: [{ key: "text", label: "Вопрос", text: "Сумма 100 рублей. Лишнее имя" }] };

describe("privacy confirmation dialog", () => {
  it("lets the person remove data before explicit confirmation", async () => {
    render(<PrivacyReview />);
    let answer!: ReturnType<typeof requestPrivacyReview>;
    act(() => { answer = requestPrivacyReview(preview); });
    const field = screen.getByLabelText("Вопрос");
    fireEvent.change(field, { target: { value: "Сумма 100 рублей" } });
    await userEvent.click(screen.getByRole("button", { name: "Отправить подготовленный текст" }));
    expect(await answer).toEqual({ confirmed: true, parts: [{ key: "text", label: "Вопрос", text: "Сумма 100 рублей" }] });
  });
  it("cancels without approving and explains local-only extraction", async () => {
    render(<PrivacyReview />);
    let answer!: ReturnType<typeof requestPrivacyReview>;
    act(() => { answer = requestPrivacyReview({ privacyPreview: true, parts: [], localOnly: true }); });
    const rejected = expect(answer).rejects.toThrow("Отправка отменена");
    expect(screen.getByText(/Данные не будут отправлены ИИ/)).toBeVisible();
    expect(screen.getByRole("button", { name: "Заполнить локально" })).toBeVisible();
    await userEvent.click(screen.getByRole("button", { name: "Отмена" }));
    await rejected;
  });
});
