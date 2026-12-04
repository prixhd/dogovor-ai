import type { Metadata } from "next";
import { notFound } from "next/navigation";
import { CourtIcon } from "@/components/lawyer/CourtIcon";
import { LawyerButton } from "@/components/lawyer/LawyerButton";
import { siteLawyer } from "@/lib/siteInfo";

export const metadata: Metadata = {
  title: "Судебные документы",
  description: "Исковые заявления, отзывы и ходатайства готовит юрист. Напишите в Telegram и опишите спор.",
  alternates: { canonical: "/court" },
};
// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

/** Client, 04.12: court documents apart from ordinary ones; for now they lead to the lawyer. */
export default function CourtPage() {
  const lawyer = siteLawyer();
  if (!lawyer) notFound();
  return (
    <div className="mx-auto grid max-w-[1040px] items-center gap-10 px-4 py-14 sm:px-6 md:grid-cols-[1fr_auto]">
      <div className="flex flex-col gap-5">
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Судебные документы</h1>
        <p className="max-w-[600px] text-lg text-text-2">В суде важны сроки, подсудность и расчёты, поэтому судебные документы готовит юрист, а не шаблон.</p>
        <ul className="flex list-disc flex-col gap-1.5 pl-5 text-text-2">
          <li>исковое заявление и заявление о выдаче судебного приказа;</li>
          <li>отзыв на иск;</li>
          <li>ходатайства и жалобы.</li>
        </ul>
        <p className="text-text-2">Напишите юристу в Telegram: опишите спор и приложите документы.</p>
        <LawyerButton lawyer={lawyer} className="self-start" />
      </div>
      <CourtIcon className="mx-auto size-40 text-text md:size-56" />
    </div>
  );
}
