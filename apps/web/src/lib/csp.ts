/**
 * Content Security Policy for the site. Scripts run only from our origin or
 * with this request's nonce ('strict-dynamic' lets Next's own scripts load
 * their chunks); no plugins, no framing, forms post only to us. Styles keep
 * 'unsafe-inline' (Tailwind and the code editor set inline styles); images
 * allow any https host because articles may embed external pictures — an
 * accepted risk (see docs/decisions.md).
 */
export function buildCsp(nonce: string, dev: boolean): string {
  const script = ["'self'", `'nonce-${nonce}'`, "'strict-dynamic'", ...(dev ? ["'unsafe-eval'"] : [])];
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

/** 128 random bits, base64. */
export function newNonce(): string {
  const b = new Uint8Array(16);
  crypto.getRandomValues(b);
  return btoa(String.fromCharCode(...b));
}
