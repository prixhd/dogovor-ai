/** Thin fetch wrapper for the Go API (proxied at /api). */
import { PrivacyReviewCancelledError, privacyPreview, requestPrivacyReview } from "./privacyReview";
import { MFA_REQUIRED_EVENT } from "./mfa";

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string, public fields?: Record<string, string>) {
    super(message);
  }
}

/** Reads the CSRF cookie: `__Host-csrf_token` (Secure) is preferred over the plain name (local dev). */
export function csrfToken(): string {
  if (typeof document === "undefined") return "";
  const m = document.cookie.match(/(?:^|; )__Host-csrf_token=([^;]+)/) ?? document.cookie.match(/(?:^|; )csrf_token=([^;]+)/);
  return m ? decodeURIComponent(m[1]) : "";
}

export async function api<T>(path: string, init: RequestInit & { json?: unknown } = {}): Promise<T> {
  const { json, headers, ...rest } = init;
  const res = await apiFetch(path, {
    credentials: "same-origin",
    ...rest,
    headers: {
      ...(json !== undefined ? { "Content-Type": "application/json" } : {}),
      "X-CSRF-Token": csrfToken(),
      ...headers,
    },
    body: json !== undefined ? JSON.stringify(json) : rest.body,
  });
  if (!res.ok) await throwApiError(res);
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get("content-type") ?? "";
  return (ct.includes("application/json") ? res.json() : res.blob()) as Promise<T>;
}

export async function throwApiError(res: Response): Promise<never> {
  let code = "http_error";
  let message = res.status === 429 ? "Слишком много запросов. Попробуйте позже." : "Что-то пошло не так. Попробуйте ещё раз.";
  let fields: Record<string, string> | undefined;
  try {
    const body = await res.json();
    code = body.error ?? code;
    message = body.message ?? message;
    fields = body.fields;
    if (code === "mfa_required" && typeof window !== "undefined") {
      // The admin shell listens and shows the code screen in place.
      window.dispatchEvent(new CustomEvent(MFA_REQUIRED_EVENT, { detail: { enrolled: !!body.enrolled } }));
    }
  } catch {
    /* non-JSON error */
  }
  throw new ApiError(res.status, code, message, fields);
}

const aiPaths = new Set(["/ai/chat", "/ai/edit", "/ai/draft", "/ai/prefill", "/ai/extract", "/checks"]);

/** Preview calls never invoke a provider; confirmation is required before the final call. */
export async function apiFetch(path: string, init: RequestInit): Promise<Response> {
  if (init.method?.toUpperCase() !== "POST" || !aiPaths.has(path)) return fetch(`/api${path}`, init);
  const form = init.body instanceof FormData;
  const original = form ? init.body as FormData : JSON.parse(String(init.body ?? "{}")) as Record<string, unknown>;
  const body = (extra: Record<string, unknown>): BodyInit => {
    if (!form) return JSON.stringify({ ...original, ...extra });
    const copy = new FormData();
    (original as FormData).forEach((value, key) => {
      if (key !== "privacyPreview" && key !== "privacyReview") copy.append(key, value);
    });
    for (const [key, value] of Object.entries(extra)) copy.append(key, typeof value === "object" ? JSON.stringify(value) : String(value));
    return copy;
  };
  const prepared = await fetch(`/api${path}`, { ...init, body: body({ privacyPreview: true }) });
  if (!prepared.ok) await throwApiError(prepared);
  const preview = privacyPreview(await prepared.json());
  let approval;
  try {
    approval = await requestPrivacyReview(preview, init.signal);
  } catch (error) {
    if (error instanceof PrivacyReviewCancelledError) throw new ApiError(499, "privacy_review_cancelled", error.message);
    throw error;
  }
  if (init.signal?.aborted) throw new DOMException("Отправка отменена", "AbortError");
  return fetch(`/api${path}`, { ...init, body: body({ privacyPreview: false, privacyReview: approval }) });
}
