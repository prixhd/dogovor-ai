import { Header } from "@/components/layout/Header";
import { siteContacts } from "@/lib/siteInfo";
import { Footer } from "@/components/layout/Footer";

export default function SiteLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <Header contacts={siteContacts().length > 0} />
      <main id="main">{children}</main>
      <Footer />
    </>
  );
}
