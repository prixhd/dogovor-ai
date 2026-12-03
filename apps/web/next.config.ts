import type { NextConfig } from "next";

// Rewrites are compiled at build time: the Docker build passes
// API_INTERNAL_URL=http://api:8080 as a build arg.
const apiUrl = process.env.API_INTERNAL_URL ?? "http://localhost:8080";

const nextConfig: NextConfig = {
  // `next dev` writes to .next-dev so a production build (.next) can never
  // corrupt a running dev server.
  distDir: process.env.NEXT_DIST_DIR || ".next",
  output: "standalone",
  poweredByHeader: false,
  // Dev only: keep compiled pages in memory. By default `next dev` keeps 5
  // pages and drops idle ones after a minute, so the e2e suite (≈15 routes)
  // kept recompiling pages mid-run and client navigations timed out.
  onDemandEntries: { maxInactiveAge: 60 * 60 * 1000, pagesBufferLength: 100 },
  experimental: {
    // Cached pages live in memory only (LRU, cacheMaxMemorySize, 50 MB by
    // default): article pages are cached per address on first visit, and on
    // disk every random /articles/<anything> a bot asks for would add files
    // without limit. Memory is also faster; a restart just re-renders.
    isrFlushToDisk: false,
    // The /api rewrite proxy aborts after 30 s by default; a contract check
    // with a real model takes up to 150 s on the API side (drafting up to 120 s).
    proxyTimeout: 180_000,
  },
  // The browser talks to the Go API through the same origin, so session
  // cookies stay first-party and SameSite=Lax works.
  async rewrites() {
    return [{ source: "/api/:path*", destination: `${apiUrl}/:path*` }];
  },
  async headers() {
    return [
      {
        source: "/:path*",
        headers: [
          { key: "X-Content-Type-Options", value: "nosniff" },
          { key: "X-Frame-Options", value: "DENY" },
          { key: "Referrer-Policy", value: "strict-origin-when-cross-origin" },
          { key: "Permissions-Policy", value: "camera=(), microphone=(), geolocation=()" },
        ],
      },
    ];
  },
};

export default nextConfig;
