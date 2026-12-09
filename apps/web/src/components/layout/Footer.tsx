import Link from "next/link";
import { ContactIcon } from "./ContactIcon";
import { Logo } from "./Logo";
import { siteContacts, siteLegal } from "@/lib/siteInfo";

const docLink = "flex min-h-11 items-center text-sm text-text-2 transition-colors hover:text-text sm:min-h-0";

/**
 * Site footer, laid out after the footer-01 block (owner, 09.12): a brand
 * column on the left, the content columns on the right, a thin bottom bar and
 * a large faded wordmark that bleeds off the bottom edge. Content keeps the
 * client's edits of 02.12: no duplicate navigation (the main sections are in
 * the header); the company's requisites, required by law, as a table that
 * shows «будет указано» until the legal entity is set (LEGAL_* in the
 * environment); the site's legal documents; contacts once they are set, as
 * plain text in the same quiet style as the requisites (owner, 08.12: the copy
 * buttons belong to the support chat, not here; never links, 05.12).
 * footer-01's newsletter form, social icons and «all systems operational» dot
 * are left out: no mailing list, no social accounts, no live health check.
 */
export function Footer() {
  const contacts = siteContacts();
  const legal = siteLegal();
  return (
    <footer className="relative overflow-hidden border-t border-line bg-surface print:hidden">
      <div className="mx-auto w-full max-w-[1240px] px-4 pt-14 sm:px-6 sm:pt-20">
        <div className="grid grid-cols-1 gap-12 lg:grid-cols-[1.2fr_2fr]">
          <div className="flex max-w-sm flex-col gap-6">
            <Logo />
            <p className="text-sm leading-6 text-text-2">
              Конструктор документов по российскому праву. Помогает составить документ, но не заменяет консультацию юриста.
            </p>
            {contacts.length > 0 && (
              <section aria-labelledby="footer-contacts" className="flex flex-col gap-3">
                <h2 id="footer-contacts" className="font-display text-sm font-bold">Контакты</h2>
                <dl className="grid grid-cols-[auto_1fr] gap-x-3 gap-y-1.5 text-sm">
                  {contacts.map((c) => (
                    <div key={c.label} className="contents">
                      <dt className="flex items-center">
                        <ContactIcon kind={c.kind} className="text-text-2" />
                        <span className="sr-only">{c.label}</span>
                      </dt>
                      <dd className="select-all break-words text-text">{c.value}</dd>
                    </div>
                  ))}
                </dl>
              </section>
            )}
          </div>

          <div className="grid grid-cols-1 gap-10 sm:grid-cols-[1.6fr_1fr] sm:gap-8">
            <section aria-labelledby="footer-legal">
              <h2 id="footer-legal" className="font-display text-sm font-bold">Юридическая информация</h2>
              <table className="mt-4 w-full text-sm">
                <tbody>
                  {legal.map((r) => (
                    <tr key={r.label} className="border-b border-line/70 last:border-0">
                      <th scope="row" className="py-1.5 pr-4 text-left font-normal text-text-2">{r.label}</th>
                      <td className="py-1.5 text-text">{r.value}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </section>

            <nav aria-labelledby="footer-docs">
              <h2 id="footer-docs" className="font-display text-sm font-bold">Документы сайта</h2>
              <ul className="mt-3 flex flex-col gap-1 sm:mt-4 sm:gap-3">
                <li><Link href="/legal/terms" className={docLink}>Пользовательское соглашение</Link></li>
                <li><Link href="/legal/privacy" className={docLink}>Политика обработки персональных данных</Link></li>
                {contacts.length > 0 && <li><Link href="/contacts" className={docLink}>Контакты</Link></li>}
              </ul>
            </nav>
          </div>
        </div>

        <div className="mt-14 flex flex-col gap-2 border-t border-line py-6 text-caption text-text-2 sm:mt-16 sm:flex-row sm:items-center sm:justify-between">
          <span>© {new Date().getFullYear()} договор.ai</span>
          <span>Сделано для документов по праву РФ</span>
        </div>
      </div>

      {/* Decorative wordmark: faded top to bottom, cut by the footer's edge. */}
      <div aria-hidden="true" data-slot="footer-wordmark" className="pointer-events-none mx-auto max-w-[1240px] select-none px-4 sm:px-6">
        <p
          translate="no"
          className="-mb-[0.24em] bg-gradient-to-b from-text/15 to-transparent bg-clip-text text-center font-display text-[clamp(4rem,17vw,13rem)] leading-none font-extrabold tracking-tighter text-transparent"
        >
          договор<span className="bg-gradient-to-b from-accent/40 to-transparent bg-clip-text">.ai</span>
        </p>
      </div>
    </footer>
  );
}
