import { Header } from "@/components/layout/Header";
import { SupportProvider } from "@/components/support/SupportProvider";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";
import { supportEnabled } from "@/lib/supportConfig";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export default async function AppLayout({ children }: { children: React.ReactNode }) {
  const support = await supportEnabled();
  const contacts = siteContacts();
  return (
    <SupportProvider enabled={support} contacts={contacts}>
      <Header articles={articlesEnabled()} contacts={contacts.length > 0} lawyer={support} />
      <main id="main">{children}</main>
    </SupportProvider>
  );
}
