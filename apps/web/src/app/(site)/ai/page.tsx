import type { Metadata } from "next";
import { Sparkles, ShieldCheck, ScrollText, FilePlus2 } from "lucide-react";
import { AISection } from "@/components/ai/AISection";
import { tabFromParams } from "@/lib/aiSection";
import { firstParam } from "@/lib/sections";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = {
  title: "ИИ-помощник",
  description: "Объясните ИИ, какую задачу хотите решить: он подберёт шаблон из каталога, заполнит анкету или составит документ.",
  alternates: { canonical: "/ai" },
};

type Props = { searchParams: Promise<{ q?: string | string[]; mode?: string | string[]; tab?: string | string[]; c?: string | string[] }> };

/** AI section: picking a document for a task, drafting a document, history. */
export default async function AIPage({ searchParams }: Props) {
  const sp = await searchParams;
  const q = firstParam(sp.q);
  const tab = tabFromParams(firstParam(sp.mode), firstParam(sp.tab));
  return (
    <div className="mx-auto grid max-w-[1240px] gap-10 px-4 py-10 sm:px-6 lg:grid-cols-[1fr_1.6fr] lg:py-14">
      <div className="order-2 flex flex-col gap-5 lg:order-1">
        {/* Named as in the menu (design review 09.12). */}
        <h1 className="flex items-center gap-3 font-display text-4xl font-extrabold leading-tight tracking-tight sm:text-5xl"><Sparkles className="size-8 shrink-0 text-ai-strong" aria-hidden />ИИ-помощник</h1>
        <p className="text-lg text-text-2">Расскажите своими словами, что случилось. Помощник подберёт шаблон из каталога или составит документ по вашему описанию.</p>
        <ul className="flex flex-col gap-3 text-text-2">
          <li className="flex gap-3"><FilePlus2 className="mt-0.5 size-5 shrink-0 text-ai-strong" />Опишите документ, и ИИ составит его: правки и скачивание DOCX, как в конструкторе</li>
          <li className="flex gap-3"><ScrollText className="mt-0.5 size-5 shrink-0 text-ai-strong" />В конструкторе документов помощник предлагает правки прямо в договоре</li>
          <li className="flex gap-3"><ShieldCheck className="mt-0.5 size-5 shrink-0 text-success" />Перед отправкой проверьте подготовленный текст и удалите лишние личные сведения</li>
        </ul>
        <p className="text-sm text-text-2">ИИ помогает разобраться, но не заменяет консультацию юриста.</p>
      </div>
      <div className="order-1 lg:order-2">
        <AISection initialTab={tab} q={q} initialConversation={firstParam(sp.c) || undefined} />
      </div>
    </div>
  );
}
