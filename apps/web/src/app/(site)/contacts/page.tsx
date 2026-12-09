import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { SupportButton } from "@/components/support/SupportButton";
import { ContactIcon } from "@/components/layout/ContactIcon";
import { CopyBlock } from "@/components/ui/CopyBlock";
import { siteContacts } from "@/lib/siteInfo";
import { supportEnabled } from "@/lib/supportConfig";

export const metadata: Metadata = {
  title: "Контакты",
  description: "Как связаться с сервисом договор.ai: контакты и вопрос в поддержку прямо на сайте.",
  alternates: { canonical: "/contacts" },
};
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

/** Contacts page: exists only once the site's contacts are set (CONTACT_* in
 *  the environment). Contacts are blocks to copy, not links (owner, 05.12). */
export default async function ContactsPage() {
  const contacts = siteContacts();
  if (!contacts.length) notFound();
  const support = await supportEnabled();
  return (
    <div className="mx-auto flex max-w-[760px] flex-col gap-8 px-4 py-14 sm:px-6">
      <header className="flex flex-col gap-3">
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Контакты</h1>
        <p className="text-lg text-text-2">Вопросы о сервисе, документах и оплате. С юридическим вопросом — к юристу: кнопка «Помощь» внизу экрана.</p>
      </header>
      <div className="flex flex-col gap-3">
        {contacts.map((c) => <CopyBlock key={c.label} label={c.label} value={c.value} icon={<ContactIcon kind={c.kind} className="size-5 text-text-2" />} />)}
      </div>
      <p className="text-sm text-text-2">Нажмите на контакт, чтобы скопировать.</p>
      {support && <SupportButton topic="support" variant="secondary" className="self-start">Написать в поддержку</SupportButton>}
      <p className="text-sm text-text-2">Сервис помогает составить документ, но не заменяет консультацию юриста.</p>
    </div>
  );
}
