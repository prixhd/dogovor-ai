import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { Reply, ScrollText, Stamp } from "lucide-react";
import { CourtIcon } from "@/components/lawyer/CourtIcon";
import { FeatureCard, FeatureGrid } from "@/components/ui/FeatureCard";
import { SupportButton } from "@/components/support/SupportButton";
import { supportStatus } from "@/lib/supportConfig";

export const metadata: Metadata = {
  title: "Судебные документы",
  description: "Исковые заявления, отзывы и ходатайства готовит юрист. Напишите юристу на сайте и опишите спор.",
  alternates: { canonical: "/court" },
};
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

const court = [
  { icon: ScrollText, title: "Исковое заявление", text: "Чтобы начать спор в суде: требования, расчёт и доказательства." },
  { icon: Reply, title: "Отзыв на иск", text: "Ответ на иск, который подали против вас." },
  { icon: Stamp, title: "Ходатайство", text: "Просьба к суду по ходу дела, например отложить заседание или истребовать доказательства." },
];

/** Client, 04.12: court documents apart from ordinary ones; for now they lead to the lawyer. */
export default async function CourtPage() {
  const status = await supportStatus();
  if (status === "disabled") notFound();
  if (status === "unavailable") {
    return <section className="mx-auto max-w-[1240px] px-4 py-14 sm:px-6">
      <h1 className="font-display text-4xl font-extrabold">Судебные документы</h1>
      <p className="mt-4 text-text-2" role="status">Приём обращений временно недоступен. Обновите страницу через несколько минут.</p>
    </section>;
  }
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-12 px-4 py-14 sm:px-6">
      <div className="grid items-center gap-10 md:grid-cols-[1fr_auto]">
        <div className="flex flex-col gap-5">
          <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Судебные документы</h1>
          <p className="max-w-[600px] text-lg text-text-2">В суде важны сроки, подсудность и расчёты, поэтому судебные документы готовит юрист, а не шаблон.</p>
          <p className="text-text-2">Напишите юристу прямо на сайте и опишите спор.</p>
          <SupportButton topic="lawyer" category="court" className="self-start">Написать юристу</SupportButton>
        </div>
        <CourtIcon className="mx-auto size-40 text-text md:size-56" />
      </div>
      <FeatureGrid as="ul" className="sm:grid-cols-3">
        {court.map(({ icon: Icon, title, text }) => (
          <FeatureCard key={title} as="li" level={2} icon={<Icon />} title={title}>{text}</FeatureCard>
        ))}
      </FeatureGrid>
    </div>
  );
}
