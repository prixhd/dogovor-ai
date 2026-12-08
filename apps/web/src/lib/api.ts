/** Thin fetch wrapper for the Go API (proxied at /api). */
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
  const res = await fetch(`/api${path}`, {
    credentials: "same-origin",
    ...rest,
    headers: {
      ...(json !== undefined ? { "Content-Type": "application/json" } : {}),
      "X-CSRF-Token": csrfToken(),
      ...headers,
    },
    body: json !== undefined ? JSON.stringify(json) : rest.body,
  });
  if (!res.ok) {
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
  if (res.status === 204) return undefined as T;
  const ct = res.headers.get("content-type") ?? "";
  return (ct.includes("application/json") ? res.json() : res.blob()) as Promise<T>;
}
