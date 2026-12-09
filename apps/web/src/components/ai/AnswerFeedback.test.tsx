// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { json, mockFetch, sentBody } from "@/test/fetch";
import { AnswerFeedback } from "./AnswerFeedback";

describe("AnswerFeedback", () => {
  it("a thumbs up sends the rating and the cited articles, nothing else", async () => {
    const f = mockFetch(new Response(null, { status: 204 }));
    render(<AnswerFeedback citations={["ст. 196 ГК РФ"]} />);
    await userEvent.setup().click(screen.getByRole("button", { name: "Полезный ответ" }));
    expect(await screen.findByText("Спасибо за оценку")).toBeInTheDocument();
    expect(String(f.mock.calls[0][0])).toBe("/api/ai/feedback");
    expect(sentBody(f)).toEqual({ task: "chat", rating: 1, citations: ["ст. 196 ГК РФ"] });
  });

  it("a thumbs down asks what is wrong and sends the reason", async () => {
    const f = mockFetch(new Response(null, { status: 204 }));
    render(<AnswerFeedback citations={[]} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Бесполезный ответ" }));
    expect(f).not.toHaveBeenCalled();
    expect(screen.getByText(/без текста переписки/)).toBeInTheDocument();
    await u.click(screen.getByRole("button", { name: "Зря отказал" }));
    expect(await screen.findByText("Спасибо за оценку")).toBeInTheDocument();
    expect(sentBody(f)).toEqual({ task: "chat", rating: -1, reason: "refused", citations: [] });
  });

  it("a failed request says so and lets the user try again", async () => {
    mockFetch(json(429, { error: "rate_limited", message: "Слишком много попыток. Попробуйте позже" }), new Response(null, { status: 204 }));
    render(<AnswerFeedback citations={[]} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Полезный ответ" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Не удалось отправить оценку");
    await u.click(screen.getByRole("button", { name: "Полезный ответ" }));
    expect(await screen.findByText("Спасибо за оценку")).toBeInTheDocument();
  });
});
