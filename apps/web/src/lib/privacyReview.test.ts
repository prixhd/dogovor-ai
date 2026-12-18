import { afterEach, describe, expect, it, vi } from "vitest";
import { apiFetch } from "./api";
import { privacyPreview, requestPrivacyReview, subscribePrivacyReview } from "./privacyReview";

const preview = { privacyPreview: true as const, parts: [{ key: "text", label: "Вопрос", text: "Сумма 100 рублей, имя скрыто" }] };
let unsubscribe: (() => void) | undefined;
afterEach(() => { unsubscribe?.(); unsubscribe = undefined; vi.unstubAllGlobals(); });

function network() {
  const fetcher = vi.fn().mockResolvedValueOnce(Response.json(preview)).mockResolvedValueOnce(Response.json({ ok: true }));
  vi.stubGlobal("fetch", fetcher);
  return fetcher;
}

describe("AI privacy review request boundary", () => {
  it("sends only an edited and explicitly confirmed second request", async () => {
    const fetcher = network();
    unsubscribe = subscribePrivacyReview((review) => {
      if (review) review.finish([{ ...review.preview.parts[0], text: "Сумма 100 рублей" }]);
    });
    await apiFetch("/ai/draft", { method: "POST", body: JSON.stringify({ description: "Исходный рассказ" }) });
    expect(fetcher).toHaveBeenCalledTimes(2);
    expect(JSON.parse(fetcher.mock.calls[0][1].body).privacyPreview).toBe(true);
    expect(JSON.parse(fetcher.mock.calls[1][1].body).privacyReview).toEqual({ confirmed: true, parts: [{ key: "text", label: "Вопрос", text: "Сумма 100 рублей" }] });
  });

  it("does not make the final request after cancellation", async () => {
    const fetcher = network();
    unsubscribe = subscribePrivacyReview((review) => review?.finish(null));
    await expect(apiFetch("/ai/edit", { method: "POST", body: "{}" })).rejects.toThrow("Данные не отправлены ИИ");
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("discards pending content on abort", async () => {
    const fetcher = network();
    const controller = new AbortController();
    unsubscribe = subscribePrivacyReview((review) => { if (review) controller.abort(); });
    await expect(apiFetch("/ai/chat", { method: "POST", body: "{}", signal: controller.signal })).rejects.toMatchObject({ name: "AbortError" });
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("fails closed if the preview endpoint returns an ordinary AI result", async () => {
    const fetcher = vi.fn().mockResolvedValue(Response.json({ summary: "Unexpected result" }));
    vi.stubGlobal("fetch", fetcher);
    await expect(apiFetch("/ai/edit", { method: "POST", body: "{}" })).rejects.toThrow("Не удалось подготовить текст");
    expect(fetcher).toHaveBeenCalledTimes(1);
  });

  it("rejects pending review when its UI unmounts and rejects overlapping reviews", async () => {
    unsubscribe = subscribePrivacyReview(() => {});
    const first = requestPrivacyReview(preview);
    await expect(requestPrivacyReview(preview)).rejects.toThrow("Не удалось открыть");
    unsubscribe();
    await expect(first).rejects.toThrow("Отправка отменена");
  });

  it("keeps file uploads and the explicit approval separate", async () => {
    const fetcher = network();
    unsubscribe = subscribePrivacyReview((review) => review?.finish(review.preview.parts));
    const body = new FormData();
    body.append("file", new Blob(["contract"]), "contract.txt");
    await apiFetch("/checks", { method: "POST", body });
    expect(body.has("privacyReview")).toBe(false);
    expect(fetcher.mock.calls[0][1].body.get("privacyPreview")).toBe("true");
    expect(JSON.parse(fetcher.mock.calls[1][1].body.get("privacyReview")).confirmed).toBe(true);
    expect(fetcher.mock.calls[1][1].body.get("file").name).toBe("contract.txt");
  });

  it("accepts an empty local-only preview and rejects a malformed duplicate key", () => {
    expect(privacyPreview({ privacyPreview: true, parts: [], localOnly: true }).localOnly).toBe(true);
    expect(() => privacyPreview({ ...preview, parts: [...preview.parts, ...preview.parts] })).toThrow();
  });
});
