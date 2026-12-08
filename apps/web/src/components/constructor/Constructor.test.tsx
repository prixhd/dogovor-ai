// @vitest-environment jsdom
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { json, routeFetch } from "@/test/fetch";
import { LinkMock, navigationMock } from "@/test/next";
import type { RenderedBlock, RenderedDoc, Template } from "@/lib/template";
import { Constructor } from "./Constructor";

type SheetProps = { doc: RenderedDoc | null; activeField?: string; onFieldClick?: unknown; highlight?: unknown; renderExtra?: unknown };
const sheet = vi.hoisted(() => ({ calls: [] as SheetProps[] }));
vi.mock("./DocSheet", () => ({
  DocSheet: (p: SheetProps) => {
    sheet.calls.push(p);
    return null;
  },
}));
vi.mock("next/navigation", () => navigationMock);
vi.mock("next/link", () => ({ default: LinkMock }));
vi.mock("@/lib/auth", () => ({ useAuth: () => ({ user: null, loading: false }) }));

const t: Template = {
  slug: "nda", version: 1, title: "NDA", category: "c", description: "", status: "draft", minutes: 5, roles: [],
  steps: [{ id: "s", title: "Шаг", fields: [{ id: "city", label: "Город", type: "text" }] }],
};
const block: RenderedBlock = { id: "b1", style: "p", segments: [{ t: "Текст" }], edited: true };

beforeEach(() => {
  sheet.calls = [];
  localStorage.clear();
  routeFetch((url) => (url.includes("/preview") ? json(200, { document: { title: "NDA", blocks: [block] }, errors: {} }) : json(404, {})));
});

// Review 08.12 (rerender-memo): typing in the form re-rendered every clause of
// the sheet although the text only changes when the preview answers.
describe("Constructor: the sheet while typing", () => {
  it("gets the same props until the document itself changes", async () => {
    render(<Constructor template={t} docId={null} />);
    await waitFor(() => expect(sheet.calls.at(-1)?.doc).not.toBeNull());
    await userEvent.setup().type(screen.getByLabelText("Город"), "Москва");
    const byDoc = new Map<RenderedDoc, SheetProps[]>();
    for (const c of sheet.calls) if (c.doc) byDoc.set(c.doc, [...(byDoc.get(c.doc) ?? []), c]);
    const runs = [...byDoc.values()].filter((r) => r.length > 1);
    expect(runs.length).toBeGreaterThan(0);
    for (const r of runs) {
      for (const c of r.slice(1)) {
        expect(c.renderExtra).toBe(r[0].renderExtra);
        expect(c.onFieldClick).toBe(r[0].onFieldClick);
        expect(c.highlight).toBe(r[0].highlight);
        expect(c.activeField).toBe(r[0].activeField);
      }
    }
  });
});
