import type { Metadata } from "next";
import { Sparkles, ShieldCheck, ScrollText, FilePlus2 } from "lucide-react";
import { AISection } from "@/components/ai/AISection";
import { tabFromParams } from "@/lib/aiSection";
import { firstParam } from "@/lib/sections";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "Помощь с документом",
  description: "Опишите ситуацию: ИИ подберёт документ из каталога, заполнит анкету и объяснит, на какие статьи закона он опирается.",
  alternates: { canonical: "/ai" },
};

type Props = { searchParams: Promise<{ q?: string | string[]; mode?: string | string[]; tab?: string | string[]; c?: string | string[] }> };

/** AI section: questions about norms, drafting a document, history. */
export default async function AIPage({ searchParams }: Props) {
  const sp = await searchParams;
  const q = firstParam(sp.q);
  const tab = tabFromParams(firstParam(sp.mode), firstParam(sp.tab));
  return (
    <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[1fr_1.6fr] lg:py-14">
      <div className="order-2 flex flex-col gap-5 lg:order-1">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-ai-soft px-3 py-1.5 text-caption font-medium text-ai-strong"><Sparkles className="size-4" />ИИ-помощник</span>
        <h1 className="font-display text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl">Помощь с документом</h1>
        <p className="text-lg text-text-2">Опишите ситуацию: ИИ подберёт подходящий документ из каталога, заполнит анкету по вашим данным и объяснит, на какие статьи закона он опирается.</p>
        <ul className="flex flex-col gap-3 text-text-2">
          <li className="flex gap-3"><FilePlus2 className="mt-0.5 size-5 shrink-0 text-ai-strong" />Опишите документ, и ИИ составит его: правки и скачивание DOCX, как в конструкторе</li>
          <li className="flex gap-3"><ScrollText className="mt-0.5 size-5 shrink-0 text-ai-strong" />В конструкторе документов помощник предлагает правки прямо в договоре</li>
          <li className="flex gap-3"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-success" />Паспортные данные и телефоны в модель не отправляются</li>
        </ul>
        <p className="text-sm text-text-2">ИИ помогает разобраться, но не заменяет консультацию юриста.</p>
      </div>
      <div className="order-1 lg:order-2">
        <AISection initialTab={tab} q={q} initialConversation={firstParam(sp.c) || undefined} />
      </div>
    </div>
  );
}
