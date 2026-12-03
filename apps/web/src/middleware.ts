import { NextResponse, type NextRequest } from "next/server";
import { buildCsp, newNonce } from "@/lib/csp";

/**
 * Sets a per-request Content Security Policy with a fresh nonce. Next reads
 * the nonce from the request's CSP header and puts it on its own scripts;
 * the root layout passes it to our inline theme script.
 */
export function middleware(req: NextRequest) {
  const nonce = newNonce();
  const csp = buildCsp(nonce, process.env.NODE_ENV === "development");
  const headers = new Headers(req.headers);
  headers.set("x-nonce", nonce);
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
