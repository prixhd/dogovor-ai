import { afterEach, describe, expect, it, vi } from "vitest";
import { streamChat } from "./ai";

function sse(events: object[]): Response {
  const body = events.map((e) => `data: ${JSON.stringify(e)}\n\n`).join("");
  return new Response(new Blob([body]).stream(), { status: 200, headers: { "Content-Type": "text/event-stream" } });
}

describe("chat stream", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("replaces the text shown so far when the refusal comes late", async () => {
    vi.stubGlobal("document", { cookie: "" });
    vi.stubGlobal("fetch", vi.fn(async () => sse([
      { type: "delta", text: "Начало ответа" },
      { type: "replace", text: "Я помогаю только с российским правом" },
      { type: "done", citations: [], remaining: 2, limit: 3, offTopic: true },
    ])));
    let shown = "";
    let done: { offTopic?: boolean } = {};
    await streamChat({}, { onDelta: (t) => (shown += t), onReplace: (t) => (shown = t), onDone: (d) => (done = d) });
    expect(shown).toBe("Я помогаю только с российским правом");
    expect(done.offTopic).toBe(true);
  });
});
