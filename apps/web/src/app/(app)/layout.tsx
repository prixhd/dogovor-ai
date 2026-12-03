import { Header } from "@/components/layout/Header";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <Header articles={articlesEnabled()} contacts={siteContacts().length > 0} />
      <main id="main">{children}</main>
    </>
  );
}
