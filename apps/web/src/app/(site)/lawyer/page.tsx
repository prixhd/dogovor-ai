import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { FilePen, FileSearch, Landmark } from "lucide-react";
import { FeatureCard, FeatureGrid } from "@/components/ui/FeatureCard";
import { SupportButton } from "@/components/support/SupportButton";
import { supportStatus } from "@/lib/supportConfig";
import { AuroraBackground } from "@/components/ui/AuroraBackground";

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
  const status = await supportStatus();
  if (status === "disabled") notFound();
  if (status === "unavailable") {
    return <section className="mx-auto max-w-[1240px] px-4 py-14 sm:px-6">
      <h1 className="font-display text-4xl font-extrabold">Помощь юриста</h1>
      <p className="mt-4 text-text-2" role="status">Приём обращений временно недоступен. Обновите страницу через несколько минут.</p>
    </section>;
  }
  return (
    <div className="relative isolate">
      <AuroraBackground className="inset-x-0 -top-16 h-[620px]" />
      <div className="mx-auto flex max-w-[1240px] flex-col gap-10 px-4 py-14 sm:px-6">
        <header className="flex flex-col gap-4">
          <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Помощь юриста</h1>
          <p className="max-w-[640px] text-lg text-text-2">Когда нужен не шаблон, а человек: юрист разберётся в вашей ситуации. Напишите юристу прямо на сайте и опишите задачу: ответ придёт в кабинет и на почту.</p>
          <SupportButton topic="lawyer" className="self-start">Написать юристу</SupportButton>
        </header>
        <FeatureGrid as="ul" className="sm:grid-cols-3">
          {help.map(({ icon: Icon, title, text }) => (
            <FeatureCard key={title} as="li" level={2} icon={<Icon />} title={title}>{text}</FeatureCard>
          ))}
        </FeatureGrid>
        <p className="text-sm text-text-2">Стоимость и сроки юрист называет после того, как узнает задачу.</p>
      </div>
    </div>
  );
}
