// @vitest-environment jsdom
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { json } from "@/test/fetch";
import type { Template } from "@/lib/template";
import { useDocument } from "./useDocument";

const t: Template = {
  slug: "nda", version: 1, title: "NDA", category: "c", description: "", status: "draft", minutes: 5, roles: [],
  steps: [{ id: "s", title: "Шаг", fields: [{ id: "city", label: "Город", type: "text" }] }],
};
const doc = { title: "NDA", blocks: [] };

beforeEach(() => localStorage.clear());

// Review 08.12: a preview the next keystroke made stale is cancelled, not
// left running on the server with its answer thrown away.
describe("useDocument: preview", () => {
  it("aborts the previous preview request when the data changes", async () => {
    const signals: AbortSignal[] = [];
    vi.stubGlobal("fetch", vi.fn((_url: string, init: RequestInit) => {
      signals.push(init.signal!);
      // The first answer comes at once; later ones hang until aborted.
      if (signals.length === 1) return Promise.resolve(json(200, { document: doc, errors: {} }));
      return new Promise<Response>((_, reject) => init.signal!.addEventListener("abort", () => reject(new DOMException("aborted", "AbortError"))));
    }));
    const { result } = renderHook(() => useDocument(t, null));
    await waitFor(() => expect(result.current.doc).not.toBeNull());
    act(() => result.current.setField("city", "М"));
    await waitFor(() => expect(signals).toHaveLength(2), { timeout: 1000 });
    act(() => result.current.setField("city", "Мо"));
    await waitFor(() => expect(signals[1].aborted).toBe(true), { timeout: 1000 });
  });
});
