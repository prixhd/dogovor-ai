// @vitest-environment jsdom
import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { CitationNotice, NormChip } from "./NormChip";
import { Norms } from "./Norms";

describe("citation meaning", () => {
  it("labels a known reference as present in the base, without endorsing its conclusion", () => {
    render(<><NormChip norm="ст. 57 ТК РФ" verified title="Содержание трудового договора" /><CitationNotice /></>);
    expect(screen.getByText("ст. 57 ТК РФ, есть в базе")).toHaveAttribute("title", expect.stringContaining("Правильность вывода не проверена"));
    expect(screen.getByText(/Наличие статьи в базе не подтверждает правильность вывода/)).toBeVisible();
  });

  it.each([false, undefined])("does not endorse an unknown or missing verification flag (%s)", (verified) => {
    render(<NormChip norm="ст. 9999 ГК РФ" verified={verified} />);
    expect(screen.getByText("ст. 9999 ГК РФ, не подтверждено")).toBeVisible();
    expect(screen.queryByText(/есть в базе/)).toBeNull();
  });

  it("keeps statuses distinct in a finding and explains their limits", () => {
    render(<Norms f={{ block: "p1", severity: "low", risk: "Контрольный вывод", suggestion: "Пример", op: "none", citations: [
      { ref: "ст. 57 ТК РФ", verified: true, title: "Содержание трудового договора" },
      { ref: "ст. 9999 ГК РФ", verified: false, title: "" },
    ] }} />);
    expect(screen.getByText("ст. 57 ТК РФ, есть в базе")).toBeVisible();
    expect(screen.getByText("ст. 9999 ГК РФ, не подтверждено")).toBeVisible();
    expect(screen.getByText(/применимость нормы к вашей ситуации/)).toBeVisible();
  });
});
