// Run after `next build`: fails when a private page became static (it would
// lose its CSP nonce and its scripts would be blocked) or a cached public page
// stopped being cached. Paths come from src/lib/render-modes.json, which the
// middleware uses too.
import { readFileSync } from "node:fs";
import { join } from "node:path";

const root = join(import.meta.dirname, "..");
const read = (p) => JSON.parse(readFileSync(join(root, p), "utf8"));
const modes = read("src/lib/render-modes.json");
const dist = process.env.NEXT_DIST_DIR || ".next";
const prerender = read(`${dist}/prerender-manifest.json`);
// Keys are source paths with route groups ("/(account)/account/page"), values the URLs.
const routeManifest = read(`${dist}/app-path-routes-manifest.json`);
const appRoutes = Object.values(routeManifest);

// Same rule as isStrictPath in src/lib/csp.ts.
const isStrict = (p) => modes.strictPrefixes.some((s) => (s.endsWith("/") ? p.startsWith(s) : p === s || p.startsWith(`${s}/`)));
const isParam = (p) => p.includes("[");

const errors = [];
// A page in a private route group must sit under a strict prefix, or the
// middleware gives it the public policy (a new section needs its prefix in
// render-modes.json).
for (const [source, url] of Object.entries(routeManifest)) {
  const group = modes.privateGroups.find((g) => source.split("/").includes(g));
  if (group && !isStrict(url)) errors.push(`${url}: page in ${group} is not under a strict prefix; add it to strictPrefixes in src/lib/render-modes.json`);
}
const strict = appRoutes.filter(isStrict);
for (const r of strict) {
  if (prerender.routes[r] || prerender.dynamicRoutes[r]) errors.push(`${r}: private page is prerendered; it must render per request (export const dynamic = "force-dynamic")`);
}
for (const r of modes.cached) {
  if (isParam(r)) {
    if (!prerender.dynamicRoutes[r]) errors.push(`${r}: cached page is not ISR (needs revalidate and generateStaticParams)`);
  } else if (!prerender.routes[r]) {
    errors.push(`${r}: cached page is not prerendered`);
  } else if (prerender.routes[r].initialRevalidateSeconds !== 60) {
    errors.push(`${r}: revalidate is ${prerender.routes[r].initialRevalidateSeconds}, expected 60`);
  }
}

if (errors.length) {
  console.error(`render modes check failed:\n  ${errors.join("\n  ")}`);
  process.exit(1);
}
console.log(`render modes OK: ${modes.cached.length} cached, ${strict.length} strict dynamic`);
