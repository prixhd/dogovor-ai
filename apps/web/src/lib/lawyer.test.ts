import { afterEach, describe, expect, it, vi } from "vitest";
import { checkRequest, createRequest, nextStep, OpenExistsError, LAWYER_POLL_MS, replyLabel, statusLabel } from "./lawyer";

// Requests about the site are not answered by the lawyer: no lawyer words.
describe("statusLabel", () => {
  it("names the lawyer only for lawyer requests", () => {
    expect(statusLabel({ topic: "lawyer", status: "answered" })).toBe("Юрист ответил");
    expect(statusLabel({ topic: "support", status: "answered" })).toBe("Есть ответ");
    expect(statusLabel({ topic: "support", status: "new" })).toBe("Ждёт ответа");
    expect(replyLabel("lawyer")).toBe("Ответ юриста");
    expect(replyLabel("support")).toBe("Ответ");
  });
});

describe("nextStep", () => {
  const base = { signedIn: true, missing: [] as { id: string; label: string }[], partialOk: false, requestId: null as string | null };
  it("shows the thread once a request exists", () => {
    expect(nextStep({ ...base, signedIn: false, requestId: "r1" })).toBe("thread");
  });
  it("asks a guest to sign in", () => {
    expect(nextStep({ ...base, signedIn: false })).toBe("login");
  });
  it("stops on empty required fields until the user agrees to send as is", () => {
    const missing = [{ id: "a", label: "Поле" }];
    expect(nextStep({ ...base, missing })).toBe("incomplete");
    expect(nextStep({ ...base, missing, partialOk: true })).toBe("compose");
  });
  it("composes when the document is complete", () => {
    expect(nextStep(base)).toBe("compose");
  });
  it("asks while completeness is not known yet", () => {
    expect(nextStep({ ...base, missing: null })).toBe("ask");
  });
  it("polls every 20 seconds", () => {
    expect(LAWYER_POLL_MS).toBe(20_000);
  });
});

describe("createRequest", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("reports the open request a second send collided with", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn(async () => new Response(JSON.stringify({ error: "open_exists", message: "Уже есть", fields: { id: "x" } }), { status: 409, headers: { "content-type": "application/json" } })),
    );
    const err = await createRequest({ templateSlug: "s", data: {}, edits: {}, partial: false }).catch((e) => e);
    expect(err).toBeInstanceOf(OpenExistsError);
    expect((err as OpenExistsError).id).toBe("x");
  });
});

describe("checkRequest", () => {
  afterEach(() => vi.unstubAllGlobals());
  it("sends the saved document, so the server checks against its template version", async () => {
    const f = vi.fn<(url: string, init?: RequestInit) => Promise<Response>>(async () => new Response(JSON.stringify({ missing: [] }), { status: 200, headers: { "content-type": "application/json" } }));
    vi.stubGlobal("fetch", f);
    await checkRequest("s", { a: "1" }, "doc-1");
    expect(JSON.parse(String(f.mock.calls[0][1]?.body))).toEqual({ templateSlug: "s", data: { a: "1" }, documentId: "doc-1" });
  });
});
