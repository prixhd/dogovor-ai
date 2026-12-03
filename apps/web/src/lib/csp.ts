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
export function buildCsp({ nonce, themeHash, dev }: { nonce?: string; themeHash?: string; dev: boolean }): string {
  const script = nonce
    ? ["'self'", `'nonce-${nonce}'`, "'strict-dynamic'", ...(themeHash ? [`'${themeHash}'`] : [])]
    : ["'self'", "'unsafe-inline'"];
  if (dev) script.push("'unsafe-eval'");
  const connect = ["'self'", ...(dev ? ["ws:"] : [])];
  return [
    "default-src 'self'",
    `script-src ${script.join(" ")}`,
    "style-src 'self' 'unsafe-inline'",
    "img-src 'self' data: blob: https:",
    "font-src 'self' data:",
    `connect-src ${connect.join(" ")}`,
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
