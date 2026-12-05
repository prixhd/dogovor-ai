import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { FilePen, FileSearch, Landmark } from "lucide-react";
import { SupportButton } from "@/components/support/SupportButton";
import { supportEnabled } from "@/lib/supportConfig";

export const metadata: Metadata = {
  title: "Помощь юриста",
  description: "Юрист составит или проверит документ и подготовит судебные документы. Напишите юристу прямо на сайте и опишите задачу.",
  alternates: { canonical: "/lawyer" },
};
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

const help = [
  { icon: FilePen, title: "Составит документ", text: "Когда шаблона нет или ситуация непростая: договор, претензия, заявление." },
  { icon: FileSearch, title: "Проверит документ", text: "Прочитает договор до подписания и скажет, что в нём опасно и как это исправить." },
  { icon: Landmark, title: "Подготовит судебные документы", text: "Исковое заявление, отзыв на иск, ходатайство." },
];

/** Client, 04.12: a human lawyer as a section of its own. Exists only while
 *  the site takes help requests (owner, 05.12: written on the site, no Telegram). */
export default async function LawyerPage() {
  if (!(await supportEnabled())) notFound();
  return (
    <div className="mx-auto flex max-w-[960px] flex-col gap-10 px-4 py-14 sm:px-6">
      <header className="flex flex-col gap-4">
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Помощь юриста</h1>
        <p className="max-w-[640px] text-lg text-text-2">Когда нужен не шаблон, а человек: юрист разберётся в вашей ситуации. Напишите юристу прямо на сайте и опишите задачу: ответ придёт в кабинет и на почту.</p>
        <SupportButton topic="lawyer" className="self-start">Написать юристу</SupportButton>
      </header>
      <ul className="grid gap-4 sm:grid-cols-3">
        {help.map(({ icon: Icon, title, text }) => (
          <li key={title} className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-6">
            <Icon className="size-6 text-accent-text" aria-hidden />
            <h2 className="font-display text-lg font-bold">{title}</h2>
            <p className="text-text-2">{text}</p>
          </li>
        ))}
      </ul>
      <p className="text-sm text-text-2">Стоимость и сроки юрист называет после того, как узнает задачу.</p>
    </div>
  );
}
