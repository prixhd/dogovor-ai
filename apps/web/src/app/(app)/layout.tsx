import { Header } from "@/components/layout/Header";
import { siteContacts } from "@/lib/siteInfo";

export default function AppLayout({ children }: { children: React.ReactNode }) {
  return (
    <>
      <Header contacts={siteContacts().length > 0} />
      <main id="main">{children}</main>
    </>
  );
}
