import { Header } from "@/components/layout/Header";
import { Footer } from "@/components/layout/Footer";
import { SupportProvider } from "@/components/support/SupportProvider";
import { articlesEnabled, siteContacts } from "@/lib/siteInfo";
import { supportEnabled } from "@/lib/supportConfig";

export default async function SiteLayout({ children }: { children: React.ReactNode }) {
  const support = await supportEnabled();
  const contacts = siteContacts();
  return (
    <SupportProvider enabled={support} contacts={contacts}>
      {/* The footer stays at the bottom of the screen on short pages. */}
      <div className="flex min-h-dvh flex-col">
        <Header articles={articlesEnabled()} contacts={contacts.length > 0} lawyer={support} />
        <main id="main" className="flex-1">{children}</main>
        <Footer />
      </div>
    </SupportProvider>
  );
}
