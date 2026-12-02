import Link from "next/link";
import { Logo } from "./Logo";
import { siteContacts, siteLegal } from "@/lib/siteInfo";

/**
 * Site footer (client's edits of 02.12): no duplicate navigation (the main
 * sections are in the header); the company's requisites, required by law, as a
 * table that shows «будет указано» until the legal entity is set (LEGAL_* in
 * the environment); the site's legal documents; contacts once they are set.
 */
export function Footer() {
  const contacts = siteContacts();
  const legal = siteLegal();
  return (
    <footer className="border-t border-line bg-surface">
      <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1.2fr_1.4fr_1fr]">
        <div className="flex flex-col gap-4">
          <Logo />
          <p className="max-w-xs text-sm leading-relaxed text-text-2">
            Конструктор документов по российскому праву. Помогает составить документ, но не заменяет консультацию юриста.
          </p>
          {contacts.length > 0 && (
            <ul className="flex flex-col gap-1.5 text-sm">
              {contacts.map((c) => (
                <li key={c.label}><a href={c.href} className="text-text-2 hover:text-text">{c.value}</a></li>
              ))}
            </ul>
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

        <nav aria-labelledby="footer-docs" className="flex flex-col gap-3">
          <h2 id="footer-docs" className="text-sm font-semibold">Документы сайта</h2>
          <Link href="/legal/terms" className="text-sm text-text-2 transition-colors hover:text-text">Пользовательское соглашение</Link>
          <Link href="/legal/privacy" className="text-sm text-text-2 transition-colors hover:text-text">Политика обработки персональных данных</Link>
          {contacts.length > 0 && <Link href="/contacts" className="text-sm text-text-2 transition-colors hover:text-text">Контакты</Link>}
        </nav>
      </div>
      <div className="border-t border-line">
        <div className="mx-auto flex max-w-[1240px] flex-col gap-2 px-4 py-5 text-[13px] text-text-2 sm:flex-row sm:justify-between sm:px-6">
          <span>© {new Date().getFullYear()} договор.ai</span>
          <span>Шаблоны в статусе «черновик»: не проверены юристом</span>
        </div>
      </div>
    </footer>
  );
}
