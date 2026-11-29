import type { Metadata } from "next";
import { FilePlus2, Sparkles, ShieldCheck, ScrollText } from "lucide-react";
import { PublicChat } from "@/components/ai/PublicChat";
import { draftPrompt, firstParam } from "@/lib/sections";

export const metadata: Metadata = {
  title: "ИИ-помощник по ТК и ГК РФ",
  description: "Задайте вопрос по трудовому или гражданскому праву: ответ со ссылками на статьи из базы норм. Бесплатно, с дневным лимитом.",
};

type Props = { searchParams: Promise<{ q?: string | string[]; mode?: string | string[] }> };

/**
 * AI section (full version). `?mode=draft` comes from the catalog banner: until
 * P15 adds real drafting and history, it prefills a question about the needed document.
 */
export default async function AIPage({ searchParams }: Props) {
  const sp = await searchParams;
  const q = firstParam(sp.q);
  const draft = firstParam(sp.mode) === "draft";
  return (
    <div className="bg-ink-block text-[#eceef2]">
      <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[1fr_1.6fr] lg:py-14">
        <div className="order-2 flex flex-col gap-5 lg:order-1">
          <span className="inline-flex items-center gap-2 self-start rounded-full bg-white/10 px-3 py-1.5 text-[13px]"><Sparkles className="size-4 text-[#8fa2ff]" />ИИ-помощник</span>
          <h1 className="font-display text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl">Спросите юридического помощника</h1>
          <p className="text-lg text-white/70">Ответы по Трудовому и Гражданскому кодексам со ссылками на статьи из нашей базы норм. Неподтверждённые ответы помечаются честно.</p>
          <ul className="flex flex-col gap-3 text-white/70">
            <li className="flex gap-3"><ScrollText className="mt-0.5 size-5 shrink-0 text-[#8fa2ff]" />В конструкторе документов помощник предлагает правки прямо в договоре</li>
            <li className="flex gap-3"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-[#5fd3a0]" />Паспортные данные и телефоны в модель не отправляются</li>
          </ul>
          <p className="text-sm text-white/60">ИИ помогает разобраться, но не заменяет консультацию юриста.</p>
        </div>
        <div className="order-1 flex flex-col gap-4 lg:order-2">
          {draft && (
            <div className="flex gap-3 rounded-2xl border border-[#8fa2ff]/30 bg-[#8fa2ff]/10 px-4 py-3 text-sm text-white/80" data-testid="draft-mode">
              <FilePlus2 className="mt-0.5 size-5 shrink-0 text-[#8fa2ff]" aria-hidden />
              <p id="draft-mode-note"><b className="text-white">Составить документ.</b> Составление документа по описанию скоро появится. Пока помощник подскажет, какой документ подойдёт и что в нём указать: вопрос уже в поле, проверьте его и отправьте.</p>
            </div>
          )}
          {draft ? <PublicChat initialDraft={draftPrompt(q)} inputDescribedBy="draft-mode-note" tall /> : <PublicChat initialQuestion={q} tall />}
        </div>
      </div>
    </div>
  );
}
