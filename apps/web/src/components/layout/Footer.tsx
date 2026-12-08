import Link from "next/link";
import { Logo } from "./Logo";
import { siteContacts, siteLegal } from "@/lib/siteInfo";

/**
 * Site footer (client's edits of 02.12): no duplicate navigation (the main
 * sections are in the header); the company's requisites, required by law, as a
 * table that shows «будет указано» until the legal entity is set (LEGAL_* in
 * the environment); the site's legal documents; contacts once they are set,
 * as plain text in the same quiet style as the requisites (owner, 08.12: the
 * copy buttons belong to the support chat, not here; never links, 05.12).
 */
export function Footer() {
  const contacts = siteContacts();
  const legal = siteLegal();
  return (
    <footer className="border-t border-line bg-surface print:hidden">
      <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1.2fr_1.4fr_1fr]">
        <div className="flex flex-col gap-4">
          <Logo />
          <p className="max-w-xs text-sm leading-relaxed text-text-2">
            Конструктор документов по российскому праву. Помогает составить документ, но не заменяет консультацию юриста.
          </p>
          {contacts.length > 0 && (
            <section aria-labelledby="footer-contacts" className="mt-2 flex max-w-xs flex-col gap-2">
              <h2 id="footer-contacts" className="text-sm font-semibold">Контакты</h2>
              <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1.5 text-sm">
                {contacts.map((c) => (
                  <div key={c.label} className="contents">
                    <dt className="text-text-2">{c.label}</dt>
                    <dd className="select-all break-words text-text">{c.value}</dd>
                  </div>
                ))}
              </dl>
            </section>
          )}
        </div>

        <section aria-labelledby="footer-legal" className="flex flex-col gap-3">
          <h2 id="footer-legal" className="text-sm font-semibold">Юридическая информация</h2>
          <table className="w-full text-sm">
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

        <nav aria-labelledby="footer-docs" className="flex flex-col gap-1 sm:gap-3">
          <h2 id="footer-docs" className="text-sm font-semibold">Документы сайта</h2>
          <Link href="/legal/terms" className="flex min-h-11 items-center text-sm text-text-2 transition-colors hover:text-text sm:min-h-0">Пользовательское соглашение</Link>
          <Link href="/legal/privacy" className="flex min-h-11 items-center text-sm text-text-2 transition-colors hover:text-text sm:min-h-0">Политика обработки персональных данных</Link>
          {contacts.length > 0 && <Link href="/contacts" className="flex min-h-11 items-center text-sm text-text-2 transition-colors hover:text-text sm:min-h-0">Контакты</Link>}
        </nav>
      </div>
      <div className="border-t border-line">
        <div className="mx-auto flex max-w-[1240px] flex-col gap-2 px-4 py-5 text-caption text-text-2 sm:flex-row sm:justify-between sm:px-6">
          <span>© {new Date().getFullYear()} договор.ai</span>
        </div>
      </div>
    </footer>
  );
}
