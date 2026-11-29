import Link from "next/link";

/**
 * Frame of a legal page until the lawyer's text arrives. It states plainly
 * that the text is not in force and claims no compliance with any law.
 */
export function LegalDraft({ title, intro, sections }: { title: string; intro: string; sections: { h: string; p: string }[] }) {
  return (
    <div className="mx-auto max-w-3xl px-4 py-12 sm:px-6">
      <h1 className="font-display text-4xl font-extrabold tracking-tight">{title}</h1>
      <p role="note" className="mt-6 rounded-2xl border border-accent/30 bg-accent/5 p-4 text-[15px]">
        <b>Черновик.</b> Текст готовит юрист. До публикации окончательной редакции этот документ не действует; ниже кратко описано, как сервис обращается с данными сейчас.
      </p>
      <p className="mt-6 text-text-2">{intro}</p>
      {sections.map((s) => (
        <section key={s.h} className="mt-8">
          <h2 className="font-display text-xl font-bold">{s.h}</h2>
          <p className="mt-2 leading-relaxed text-text-2">{s.p}</p>
        </section>
      ))}
      <p className="mt-10 text-sm text-text-2">
        См. также: <Link href="/legal/terms" className="underline">пользовательское соглашение</Link>, <Link href="/legal/privacy" className="underline">политика обработки персональных данных</Link>.
      </p>
    </div>
  );
}
