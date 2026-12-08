import modes from "./render-modes.json";
import { themeScript } from "./themeScript";

/**
 * Content Security Policy for the site, in two flavours (docs/decisions.md):
 * - strict (account, constructor, documents, checks, sign-in, admin): scripts
 *   only from our origin or with this request's nonce ('strict-dynamic' lets
 *   Next's own scripts load their chunks), plus the theme script by hash;
 * - public (cached content pages, one HTML for everyone, so no nonce):
 *   'unsafe-inline' for scripts, an accepted risk on pages without user content.
 * Everything else is the same: no plugins, no framing, forms post only to us.
 * Styles keep 'unsafe-inline' (Tailwind and the code editor set inline
 * styles); images allow any https host because articles may embed external
 * pictures — an accepted risk.
 */
/** Yandex SmartCaptcha (owner, 08.12): its script, frame and checks. Allowed
 * always, not only when the keys are set: the policy is built in middleware,
 * which does not know them, and the host serves only the captcha. */
const captchaHost = "https://smartcaptcha.yandexcloud.net";

export function buildCsp({ nonce, themeHash, dev }: { nonce?: string; themeHash?: string; dev: boolean }): string {
  const script = nonce
    ? ["'self'", `'nonce-${nonce}'`, "'strict-dynamic'", ...(themeHash ? [`'${themeHash}'`] : [])]
    : ["'self'", "'unsafe-inline'", captchaHost];
  if (dev) script.push("'unsafe-eval'");
  const connect = ["'self'", captchaHost, ...(dev ? ["ws:"] : [])];
  return [
    "default-src 'self'",
    `script-src ${script.join(" ")}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "font-src 'self' data:",
    `connect-src ${connect.join(" ")}`,
    `frame-src 'self' ${captchaHost}`,
    "object-src 'none'",
    "base-uri 'self'",
    "form-action 'self'",
    "frame-ancestors 'none'",
    // Violations are reported to the API (directive and origin only).
    "report-uri /api/csp-report",
  ].join("; ");
}

/** Pages that render per request and keep the strict policy. A prefix ending
 * in "/" matches only its children; any other matches itself and its children. */
export function isStrictPath(pathname: string): boolean {
  return modes.strictPrefixes.some((p) => (p.endsWith("/") ? pathname.startsWith(p) : pathname === p || pathname.startsWith(`${p}/`)));
}

/**
 * A document keeps the CSP it was loaded with; a client-side navigation only
 * fetches data (RSC). So a data request for a private page made from a public
 * page (or from an unknown one) gets no data: the router then loads a new
 * document, which comes with the strict policy. The referer is the page the
 * navigation started on (same-origin requests send the full URL).
 */
export function needsFullLoad(pathname: string, req: { data: boolean; referer: string | null }): boolean {
  if (!req.data || !isStrictPath(pathname)) return false;
  try {
    return !isStrictPath(new URL(req.referer ?? "").pathname);
  } catch {
    return true;
  }
}

/** A router data request rather than a page load. Next strips its own RSC
 * headers before middleware, so this reads the browser's Fetch Metadata:
 * Sec-Fetch-Mode is "navigate" only for page loads, and the router fetches
 * from its own origin (Sec-Fetch-Site "same-origin"; browsers send both).
 * Other clients get the page: crawlers and curl send neither, and Node's
 * fetch sends a fixed Sec-Fetch-Mode "cors" without Sec-Fetch-Site — link
 * previews and SEO tools got an empty 204 (SEO review 08.12). */
export function isDataRequest(headers: Headers): boolean {
  const mode = headers.get("sec-fetch-mode");
  return mode !== null && mode !== "navigate" && headers.get("sec-fetch-site") === "same-origin";
}

let themeHashCache: Promise<string> | undefined;
/** "sha256-<base64>" of the inline theme script, computed once (Web Crypto: works in middleware). */
export function themeHash(): Promise<string> {
  themeHashCache ??= crypto.subtle.digest("SHA-256", new TextEncoder().encode(themeScript)).then((buf) => `sha256-${btoa(String.fromCharCode(...new Uint8Array(buf)))}`);
  return themeHashCache;
}

/** 128 random bits, base64. */
export function newNonce(): string {
  const b = new Uint8Array(16);
  crypto.getRandomValues(b);
  return btoa(String.fromCharCode(...b));
}
