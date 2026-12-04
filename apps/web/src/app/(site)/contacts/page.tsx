import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { siteContacts, siteLawyer } from "@/lib/siteInfo";

export const metadata: Metadata = {
  title: "Контакты",
  description: "Как связаться с сервисом договор.ai: почта, телефон, Telegram.",
  alternates: { canonical: "/contacts" },
};
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

/** Contacts page: exists only once the site's contacts are set (CONTACT_* in
 *  the environment); the lawyer (LAWYER_TELEGRAM) is an extra row. */
export default function ContactsPage() {
  const site = siteContacts();
  if (!site.length) notFound();
  const lawyer = siteLawyer();
  const contacts = lawyer ? [...site, lawyer] : site;
  return (
    <div className="mx-auto flex max-w-[760px] flex-col gap-8 px-4 py-14 sm:px-6">
      <header className="flex flex-col gap-3">
        <h1 className="font-display text-3xl font-extrabold tracking-tight sm:text-4xl">Контакты</h1>
        <p className="text-lg text-text-2">Вопросы о сервисе, документах и оплате. С юридическим вопросом — к юристу.</p>
      </header>
      <dl className="flex flex-col divide-y divide-line overflow-hidden rounded-2xl border border-line bg-surface">
        {contacts.map((c) => (
          <div key={c.label} className="flex flex-wrap items-baseline justify-between gap-2 px-6 py-5">
            <dt className="text-text-2">{c.label}</dt>
            <dd><a href={c.href} className="text-lg font-semibold hover:text-accent-text">{c.value}</a></dd>
          </div>
        ))}
      </dl>
      <p className="text-sm text-text-2">Сервис помогает составить документ, но не заменяет консультацию юриста.</p>
    </div>
  );
}
