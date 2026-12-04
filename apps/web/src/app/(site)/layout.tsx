import { Header } from "@/components/layout/Header";
import { articlesEnabled, siteContacts, siteLawyer } from "@/lib/siteInfo";
import { Footer } from "@/components/layout/Footer";

export default function SiteLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <Header articles={articlesEnabled()} contacts={siteContacts().length > 0} lawyer={siteLawyer() !== null} />
      <main id="main">{children}</main>
      <Footer />
    </>
  );
}
