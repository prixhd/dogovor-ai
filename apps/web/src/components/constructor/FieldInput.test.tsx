// @vitest-environment jsdom
import { fireEvent, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import type { Field } from "@/lib/template";
import { FieldInput } from "./FieldInput";

let last: unknown;
function Host({ field, initial }: { field: Partial<Field> & Pick<Field, "type">; initial?: unknown }) {
  const [v, setV] = useState<unknown>(initial);
  const f = { id: "f", label: "Поле", ...field } as Field;
  return (
    <FieldInput
      field={f}
      value={v}
      onChange={(x) => {
        last = x;
        setV(x);
      }}
    />
  );
}
const box = () => screen.getByLabelText("Поле");

describe("FieldInput: requisites", () => {
  it.each([
    ["inn", 12],
    ["ogrn", 15],
    ["bik", 9],
    ["account", 20],
  ] as const)("%s: digits only, cut at %i, pasted text with words keeps all digits", async (type, max) => {
    render(<Host field={{ type }} />);
    await userEvent.click(box());
    await userEvent.paste(`№ ${"1".repeat(max - 1)}`);
    expect(box()).toHaveValue("1".repeat(max - 1));
    await userEvent.type(box(), "23");
    expect(box()).toHaveValue("1".repeat(max - 1) + "2");
  });
});

describe("FieldInput: number", () => {
  it.each([
    ["42", 42],
    ["007", 7],
    ["1 000", 1000],
    ["-5", 5], // the minus is dropped: numbers here are never negative
    ["3,5", 35], // no decimals in a number field: «3,5» reads as 35
    ["abc", ""],
  ])("typing %j stores %j", async (typed, want) => {
    render(<Host field={{ type: "number" }} />);
    await userEvent.type(box(), typed);
    expect(last).toBe(want);
  });

  // Finding: no length cap, so 25 digits become 1e24 (precision lost); the
  // server checks min/max only where the template sets them.
  it("a very long number loses precision", () => {
    render(<Host field={{ type: "number" }} />);
    fireEvent.change(box(), { target: { value: "1234567890123456789012345" } });
    expect(last).toBe(1.2345678901234568e24);
  });
});

describe("FieldInput: money, text, textarea", () => {
  it("money keeps digits, separators and spaces only", async () => {
    render(<Host field={{ type: "money" }} />);
    await userEvent.type(box(), "1 500,50 руб.");
    expect(box()).toHaveValue("1 500,50 .");
  });

  it.each([
    ["text", "500"],
    ["phone", "500"],
    ["email", "500"],
  ] as const)("%s is limited to %s characters", (type, max) => {
    render(<Host field={{ type }} />);
    expect(box()).toHaveAttribute("maxlength", max);
  });

  it("textarea is limited to 5000 characters and keeps Cyrillic in full", () => {
    render(<Host field={{ type: "textarea" }} />);
    expect(box()).toHaveAttribute("maxlength", "5000");
    fireEvent.change(box(), { target: { value: "ж".repeat(5000) } });
    expect(last).toHaveLength(5000);
  });

  it("toggle switches between true and false", async () => {
    render(<Host field={{ type: "toggle" }} initial={false} />);
    await userEvent.click(screen.getByRole("switch"));
    expect(last).toBe(true);
    await userEvent.click(screen.getByRole("switch"));
    expect(last).toBe(false);
  });

  it("an optional select offers «Не выбрано», a required one does not", () => {
    const options = [{ value: "a", label: "А" }];
    const { unmount } = render(<Host field={{ type: "select", options }} />);
    expect(screen.getByRole("option", { name: "Не выбрано" })).toBeInTheDocument();
    unmount();
    render(<Host field={{ type: "select", options, required: true }} />);
    expect(screen.queryByRole("option", { name: "Не выбрано" })).not.toBeInTheDocument();
  });
});
