// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { UndoClause } from "./UndoClause";

// Review 05.12: after «Да» the old «Да / Нет» stayed for ~220 ms, until the
// document re-rendered without the clause; a second «Да» could land there.
describe("UndoClause", () => {
  it("hides the question at once after «Да»", async () => {
    const onConfirm = vi.fn();
    render(<UndoClause inserted num="5." onConfirm={onConfirm} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Убрать пункт 5" }));
    await u.click(screen.getByRole("button", { name: "Да" }));
    expect(onConfirm).toHaveBeenCalledTimes(1);
    expect(screen.queryByRole("button", { name: "Да" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Нет" })).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Убрать пункт 5" })).not.toBeInTheDocument();
  });

  it("«Нет» brings the button back", async () => {
    render(<UndoClause inserted={false} onConfirm={() => {}} />);
    const u = userEvent.setup();
    await u.click(screen.getByRole("button", { name: "Вернуть исходный текст пункта" }));
    await u.click(screen.getByRole("button", { name: "Нет" }));
    expect(screen.getByRole("button", { name: "Вернуть исходный текст пункта" })).toHaveFocus();
  });
});
