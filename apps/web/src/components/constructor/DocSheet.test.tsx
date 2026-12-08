// @vitest-environment jsdom
import { useState } from "react";
import { act, render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { RenderedDoc } from "@/lib/template";
import { DocSheet } from "./DocSheet";

const hints = vi.hoisted(() => ({ renders: 0 }));
vi.mock("./ClauseHint", () => ({
  ClauseHint: () => {
    hints.renders++;
    return null;
  },
}));

const doc: RenderedDoc = { title: "NDA", blocks: [{ id: "b1", style: "p", segments: [{ t: "Текст" }], hint: "Пояснение" }] };
const highlight = {};

// Review 08.12 (rerender-memo): the sheet skips a parent render that gives it
// the same props (typing in the form changes only the form).
describe("DocSheet", () => {
  it("does not re-render with the same props", () => {
    let bump = () => {};
    function Parent() {
      const [n, setN] = useState(0);
      bump = () => setN(n + 1);
      return <DocSheet doc={doc} highlight={highlight} />;
    }
    render(<Parent />);
    expect(hints.renders).toBe(1);
    act(() => bump());
    expect(hints.renders).toBe(1);
  });
});
