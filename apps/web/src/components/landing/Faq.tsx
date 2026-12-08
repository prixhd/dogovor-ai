import Link from "next/link";
import { ArrowRight } from "lucide-react";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/Accordion";

/** Questions and answers, two columns from 768 px: an intro on the left, the
 *  list on the right (layout after Hirael FAQ 05, MIT; owner, 08.12). */
export function Faq({ items }: { items: readonly (readonly [string, string])[] }) {
  return (
    <div data-testid="faq" className="grid overflow-hidden rounded-3xl border border-line bg-surface shadow-soft md:grid-cols-[2fr_3fr]">
      <div className="flex flex-col gap-4 border-b border-line px-6 pb-8 pt-10 md:border-b-0 md:border-e md:px-10 md:py-14">
        <span className="text-xs font-semibold uppercase tracking-[0.16em] text-accent-text">{items.length} частых вопросов</span>
        <h3 className="text-balance font-serif text-4xl font-bold leading-[1.08] tracking-tight md:text-5xl">Что спрашивают чаще всего</h3>
        <p className="max-w-sm text-text-2">Не нашли ответа? Спросите ИИ-помощника: он отвечает со ссылками на статьи закона.</p>
        <Link href="/ai" className="mt-2 inline-flex items-center gap-2 self-start font-semibold text-accent-text underline-offset-4 hover:underline">
          Спросить ИИ
          <ArrowRight className="size-4" />
        </Link>
      </div>
      <div className="flex flex-col justify-center px-6 py-2 md:px-10">
        <Accordion name="faq">
          {items.map(([q, a]) => (
            <AccordionItem key={q}>
              <AccordionTrigger>{q}</AccordionTrigger>
              <AccordionContent>{a}</AccordionContent>
            </AccordionItem>
          ))}
        </Accordion>
      </div>
    </div>
  );
}
