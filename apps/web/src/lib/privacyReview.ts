export type PrivacyPart = { key: string; label: string; text: string };
export type PrivacyPreview = { privacyPreview: true; parts: PrivacyPart[]; localOnly?: boolean };
export type PrivacyApproval = { confirmed: true; parts: PrivacyPart[] };
export class PrivacyReviewCancelledError extends Error {
  constructor() { super("Отправка отменена. Данные не отправлены ИИ."); }
}

type PendingReview = { preview: PrivacyPreview; finish: (parts: PrivacyPart[] | null) => void };
let subscriber: ((review: PendingReview | null) => void) | undefined;
let pending: PendingReview | undefined;

export function subscribePrivacyReview(listener: (review: PendingReview | null) => void) {
  subscriber = listener;
  return () => {
    if (subscriber !== listener) return;
    pending?.finish(null);
    subscriber = undefined;
  };
}

export function privacyPreview(value: unknown): PrivacyPreview {
  const p = value as PrivacyPreview;
  if (!p || p.privacyPreview !== true || !Array.isArray(p.parts) || p.parts.length > 2000 ||
    p.parts.some((part) => !part || typeof part.key !== "string" || typeof part.label !== "string" || typeof part.text !== "string") ||
    new Set(p.parts.map((part) => part.key)).size !== p.parts.length ||
    p.parts.reduce((n, part) => n + part.text.length, 0) > 200_000 || (!p.parts.length && !p.localOnly)) {
    throw new Error("Не удалось подготовить текст для проверки. Отправка ИИ отменена.");
  }
  return p;
}

/** Request content is kept only until confirmation, cancellation or abort. */
export function requestPrivacyReview(preview: PrivacyPreview, signal?: AbortSignal | null): Promise<PrivacyApproval> {
  if (signal?.aborted) return Promise.reject(new DOMException("Отправка отменена", "AbortError"));
  if (!subscriber || pending) return Promise.reject(new Error("Не удалось открыть проверку данных. Повторите отправку."));
  return new Promise((resolve, reject) => {
    let settled = false;
    const abort = () => finish(null, true);
    const finish = (parts: PrivacyPart[] | null, aborted = false) => {
      if (settled) return;
      settled = true;
      signal?.removeEventListener("abort", abort);
      pending = undefined;
      subscriber?.(null);
      if (parts) resolve({ confirmed: true, parts });
      else reject(aborted ? new DOMException("Отправка отменена", "AbortError") : new PrivacyReviewCancelledError());
    };
    pending = { preview, finish };
    signal?.addEventListener("abort", abort, { once: true });
    subscriber!(pending);
  });
}
