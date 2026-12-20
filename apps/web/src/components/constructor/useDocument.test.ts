// @vitest-environment jsdom
import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { deferred, json, routeFetch } from "@/test/fetch";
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

// Design review 09.12: a failed preview is said out loud, with a retry,
// instead of an endless skeleton.
describe("useDocument: preview failure", () => {
  it("flags a failed preview and clears the flag after a successful retry", async () => {
    let fail = true;
    vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(fail ? json(500, { error: "boom" }) : json(200, { document: doc, errors: {} }))));
    const { result } = renderHook(() => useDocument(t, null));
    await waitFor(() => expect(result.current.previewFailed).toBe(true));
    expect(result.current.doc).toBeNull();
    fail = false;
    act(() => result.current.retryPreview());
    await waitFor(() => expect(result.current.doc).not.toBeNull());
    expect(result.current.previewFailed).toBe(false);
  });
});

// Owner decision 09.12: a signed-in user's questionnaire is autosaved to the
// account as a draft, so signing out (which clears the browser copy) loses nothing.
describe("useDocument: autosave to the account", () => {
  type Call = { url: string; method: string; body?: Record<string, unknown> };
  function server() {
    const calls: Call[] = [];
    vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
      const method = init.method ?? "GET";
      const body = typeof init.body === "string" ? JSON.parse(init.body) : undefined;
      if (url.includes("/preview")) return Promise.resolve(json(200, { document: doc, errors: {} }));
      calls.push({ url, method, body });
      if (method === "POST") return Promise.resolve(json(201, { document: { id: "d1", ...body } }));
      return Promise.resolve(json(200, { document: { id: "d1" } }));
    }));
    return calls;
  }

  it("creates a draft on the first change, then updates it", async () => {
    const calls = server();
    const { result } = renderHook(() => useDocument(t, null, { autosave: true, autosaveMs: 10 }));
    await waitFor(() => expect(result.current.ready).toBe(true));
    await new Promise((r) => setTimeout(r, 50));
    expect(calls).toHaveLength(0); // opening the form saves nothing

    act(() => result.current.setField("city", "Москва"));
    await waitFor(() => expect(result.current.savedId).toBe("d1"));
    expect(calls[0]).toMatchObject({ method: "POST", body: { templateSlug: "nda", draft: true, data: { city: "Москва" } } });
    await waitFor(() => expect(result.current.autosaved).toBe("saved"));

    expect(localStorage.getItem("draft:nda")).toBeNull();
    expect(localStorage.getItem("draft:nda:d1")).toBeNull();
    act(() => result.current.setField("city", "Казань"));
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[1].method).toBe("PATCH");
    expect(calls[1].url).toContain("/documents/d1");
    expect(calls[1].body).not.toHaveProperty("draft");
    expect(calls[1].body).toMatchObject({ data: { city: "Казань" } });
  });

  it("keeps a newer local edit while an older save completes", async () => {
    const reply = deferred<Response>();
    const calls = routeFetch(url => url.endsWith("/documents") ? reply.promise : json(200, { document: doc, errors: {} }));
    const { result } = renderHook(() => useDocument(t, null));
    act(() => result.current.setField("city", "Москва"));
    const pending = result.current.save();
    await waitFor(() => expect(calls.mock.calls.some(([url]) => String(url).endsWith("/documents"))).toBe(true));
    act(() => result.current.setField("city", "Казань"));
    await act(async () => {
      reply.resolve(json(201, { document: { id: "d1" } }));
      await pending;
    });
    expect(JSON.parse(localStorage.getItem("draft:nda")!)).toMatchObject({ pending: true, data: { city: "Казань" } });
  });

  it("«Сохранить» clears the draft mark", async () => {
    const calls = server();
    const { result } = renderHook(() => useDocument(t, null, { autosave: true, autosaveMs: 10 }));
    await waitFor(() => expect(result.current.ready).toBe(true));
    act(() => result.current.setField("city", "Москва"));
    await waitFor(() => expect(result.current.savedId).toBe("d1"));
    await act(() => result.current.save());
    expect(calls.at(-1)).toMatchObject({ method: "PATCH", body: { draft: false } });
  });

  it("sends nothing to the account of a guest", async () => {
    const calls = server();
    const { result } = renderHook(() => useDocument(t, null, { autosave: false, autosaveMs: 10 }));
    await waitFor(() => expect(result.current.ready).toBe(true));
    act(() => result.current.setField("city", "Москва"));
    await new Promise((r) => setTimeout(r, 80));
    expect(calls).toHaveLength(0);
  });

  it("keeps a conflicting edit and saves it separately when asked", async () => {
    const calls: Call[] = [];
    vi.stubGlobal("fetch", vi.fn((url: string, init: RequestInit = {}) => {
      const method = init.method ?? "GET";
      const body = typeof init.body === "string" ? JSON.parse(init.body) : undefined;
      if (url.includes("/preview")) return Promise.resolve(json(200, { document: doc, errors: {} }));
      calls.push({ url, method, body });
      if (method === "PATCH") return Promise.resolve(json(409, { error: "document_conflict" }));
      if (method === "POST") return Promise.resolve(json(201, { document: { id: "copy", updatedAt: "second" } }));
      return Promise.resolve(json(200, { document: { id: "saved", templateSlug: t.slug, templateVersion: t.version, data: { city: "Москва" }, title: "NDA", updatedAt: "first" } }));
    }));
    const { result } = renderHook(() => useDocument(t, "saved", { autosave: true, autosaveMs: 10 }));
    await waitFor(() => expect(result.current.ready).toBe(true));
    act(() => result.current.setField("city", "Казань"));
    await waitFor(() => expect(result.current.autosaved).toBe("conflict"));
    expect(result.current.data.city).toBe("Казань");
    expect(calls.at(-1)).toMatchObject({ method: "PATCH", body: { updatedAt: "first" } });
    await act(() => result.current.save(true));
    expect(calls.at(-1)).toMatchObject({ method: "POST", body: { templateVersion: 1, data: { city: "Казань" } } });
  });

  it("reports blocked browser storage and can retry", async () => {
    server();
    const write = vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => { throw new Error("storage blocked"); });
    try {
      const { result } = renderHook(() => useDocument(t, null));
      await waitFor(() => expect(result.current.localSaved).toBe(false));
      write.mockRestore();
      act(() => result.current.saveLocally());
      expect(result.current.localSaved).toBe(true);
    } finally {
      write.mockRestore();
    }
  });
});

it("stops a pending draft in another tab and lets a fresh editor save", async () => {
  vi.stubGlobal("fetch", vi.fn(() => Promise.resolve(json(200, { document: doc, errors: {} }))));
  const editor = renderHook(() => useDocument(t, null, { autosave: true, autosaveMs: 40 }));
  await waitFor(() => expect(editor.result.current.ready).toBe(true));
  act(() => editor.result.current.setField("city", "До очистки"));
  localStorage.clear();
  act(() => { window.dispatchEvent(new StorageEvent("storage", { key: "drafts-cleared" })); });
  act(() => editor.result.current.saveLocally());
  expect(localStorage.getItem("draft:nda")).toBeNull();
  await act(async () => { await new Promise(resolve => setTimeout(resolve, 80)); });
  expect(fetch).not.toHaveBeenCalledWith("/api/documents", expect.anything());
  editor.unmount();
  const next = renderHook(() => useDocument(t, null));
  await waitFor(() => expect(next.result.current.ready).toBe(true));
  act(() => next.result.current.setField("city", "После очистки"));
  expect(localStorage.getItem("draft:nda")).toContain("После очистки");
});
