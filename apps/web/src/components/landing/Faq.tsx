import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/Accordion";
import { faqJsonLd, jsonLdHtml } from "@/lib/seo";
import { plural } from "@/lib/heroSheet";
import { CrossDecor } from "@/components/ui/CrossDecor";

type Props = {
  items: readonly (readonly [string, string])[];
  title?: string;
  text?: string;
  /** 3 under a section title (home page), 2 where it is the section title (tariffs). */
  level?: 2 | 3;
};

/** Questions and answers, two columns from 768 px: an intro on the left, the
 *  list on the right (layout after Hirael FAQ 05, MIT; owner, 08.12). */
export function Faq({ items, title = "Что спрашивают чаще всего", text = "Не нашли ответа? Спросите ИИ-помощника: он отвечает со ссылками на статьи закона.", level = 3 }: Props) {
  const Heading = level === 2 ? "h2" : "h3";
  return (
    <div className="relative">
      <CrossDecor at="top-start" />
      <CrossDecor at="bottom-end" />
      <div data-testid="faq" className="grid overflow-hidden rounded-3xl border border-line bg-surface shadow-soft md:grid-cols-[2fr_3fr]">
        <div className="flex flex-col gap-4 border-b border-line px-6 pb-8 pt-10 md:border-b-0 md:border-e md:px-10 md:py-14">
          <span className="text-xs font-semibold uppercase tracking-[0.16em] text-accent-text">{items.length} {plural(items.length, "частый вопрос", "частых вопроса", "частых вопросов")}</span>
          <Heading className="text-balance font-display text-2xl font-extrabold leading-tight tracking-tight md:text-3xl">{title}</Heading>
          <p className="max-w-sm text-text-2">{text}</p>
          <Link href="/ai" className="mt-2 inline-flex min-h-11 items-center gap-2 self-start font-semibold text-accent-text underline-offset-4 hover:underline">
            Спросить ИИ
            <ArrowRight className="size-4" />
          </Link>
        </div>
        <div className="flex flex-col justify-center px-6 py-2 md:px-10">
          <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdHtml(faqJsonLd(items)) }} />
          <Accordion>
            {items.map(([q, a]) => (
              <AccordionItem key={q} name="faq">
                <AccordionTrigger>{q}</AccordionTrigger>
                <AccordionContent>{a}</AccordionContent>
              </AccordionItem>
            ))}
          </Accordion>
        </div>
      </div>
    </div>
  );
}
