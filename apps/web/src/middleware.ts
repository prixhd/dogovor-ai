import { NextResponse, type NextRequest } from "next/server";
import { buildCsp, isDataRequest, isStrictPath, needsFullLoad, newNonce, themeHash } from "@/lib/csp";

/**
 * Sets the Content Security Policy. Private pages (lib/render-modes.json) get
 * a fresh nonce per request: Next reads it from the request's CSP header and
 * puts it on its own scripts; the inline theme script is allowed by hash.
 * Cached public pages are one HTML for everyone, so they get the public
 * policy without a nonce.
 */
export async function middleware(req: NextRequest) {
  const dev = process.env.NODE_ENV === "development";
  // A click from a public page into a private one: answer the data request
  // with no data, so the router loads a new document under the strict policy.
  if (needsFullLoad(req.nextUrl.pathname, { data: isDataRequest(req.headers), referer: req.headers.get("referer") })) {
    return new NextResponse(null, { status: 204, headers: { "Cache-Control": "no-store" } });
  }
  if (!isStrictPath(req.nextUrl.pathname)) {
    const res = NextResponse.next();
    res.headers.set("Content-Security-Policy", buildCsp({ dev }));
    return res;
  }
  const nonce = newNonce();
  const csp = buildCsp({ nonce, themeHash: await themeHash(), dev });
  const headers = new Headers(req.headers);
  headers.set("content-security-policy", csp);
  const res = NextResponse.next({ request: { headers } });
  res.headers.set("Content-Security-Policy", csp);
  return res;
}

export const config = {
  // Pages only: the API proxy, static chunks and images keep their own headers.
  matcher: [
    {
      source: "/((?!api/|_next/static|_next/image|icon.svg$|og\\.png$|guilloche\\.svg$|robots.txt|sitemap.xml).*)",
      // Client-router prefetches fetch RSC payloads, not HTML documents. A
      // browser <link rel=prefetch> fetches HTML and must get the CSP.
      missing: [{ type: "header", key: "next-router-prefetch" }],
    },
  ],
};
