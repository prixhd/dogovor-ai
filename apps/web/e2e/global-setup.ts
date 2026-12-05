// `next dev` compiles a page on its first request. Right after a restart the
// admin pages took longer than a test's 10 s wait, so the first full run
// failed in templates.spec and lawyer-chat.spec and the second passed. Open
// the slow pages once before the specs; any id compiles a dynamic route.
// Production builds (E2E_BASE_URL) are compiled already and are left alone.
const pages = [
  "/admin",
  "/admin/templates",
  "/admin/templates/new",
  "/admin/templates/zaym",
  "/admin/lawyer",
  "/admin/lawyer/00000000-0000-0000-0000-000000000000",
  "/admin/articles",
  "/admin/articles/00000000-0000-0000-0000-000000000000",
  "/admin/users",
  "/admin/audit",
  "/admin/key-rates",
  "/admin/duty-requisites",
  "/account",
  "/account/lawyer",
  "/c/zaym",
];

export default async function globalSetup() {
  if (process.env.E2E_BASE_URL) return;
  for (const p of pages) {
    try {
      await fetch("http://localhost:3000" + p, { signal: AbortSignal.timeout(120_000) });
    } catch {
      // A page that fails to compile fails its own spec with a clearer error.
    }
  }
}
