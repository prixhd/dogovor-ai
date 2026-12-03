import type { Metadata } from "next";
import { BadgePercent } from "lucide-react";
import { TariffCards } from "@/components/tariffs/TariffCards";
import { compareRows, defaultLimits, parseLimits, plans, type Limits } from "@/lib/tariffs";

export const metadata: Metadata = {
  title: "Тарифы",
  description: "Сейчас всё бесплатно: конструктор документов, скачивание DOCX, ИИ-помощник с дневным лимитом и проверка договоров.",
  alternates: { canonical: "/tariffs" },
};

// Limits are read from the API on every request (cheap, no cache), so the page
// never disagrees with the server. A stuck API is cut off after 1.5 s and the
// page falls back to the usual values with a note that they may differ.
export const dynamic = "force-dynamic";

async function fetchLimits(): Promise<{ limits: Limits; exact: boolean }> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/ai/limits`, { cache: "no-store", signal: AbortSignal.timeout(1500) });
    const parsed = res.ok ? parseLimits(await res.json()) : null;
    return parsed ? { limits: parsed, exact: true } : { limits: defaultLimits, exact: false };
  } catch {
    return { limits: defaultLimits, exact: false };
  }
}

const faq = [
  ["Когда появятся платные тарифы?", "Сейчас сервис полностью бесплатный. Платные тарифы появятся позже; их состав и цены мы сначала покажем здесь."],
  ["Что будет с бесплатным тарифом?", "Он останется: шаблоны, скачивание DOCX после входа и ИИ-помощник с дневным лимитом будут доступны бесплатно."],
  ["Как считается лимит вопросов ИИ?", "Лимит обновляется каждый день в 03:00 по Москве. У гостя он считается на устройство и общий для одной сети, после входа — на аккаунт. Составление документа стоит 1 вопрос, проверка договора — несколько. При очень высокой нагрузке ИИ может быть временно недоступен, конструктор при этом работает."],
  ["Что делать, если лимит ИИ закончился?", "Подождите до следующего дня. Шаблоны, анкета и скачивание документов работают без ограничений."],
];

export default async function TariffsPage() {
  const { limits, exact } = await fetchLimits();
  const rows = compareRows(limits);
  const list = plans(limits);
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-12 px-4 py-10 sm:px-6 lg:py-14">
      <header className="flex max-w-3xl flex-col gap-4">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-surface-2 px-3 py-1.5 text-[13px] font-medium"><BadgePercent className="size-4 text-accent" />Тарифы</span>
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Сейчас всё бесплатно</h1>
        <p className="text-lg text-text-2">Шаблоны и скачивание документов бесплатны без ограничений. ИИ-помощник, составление и проверка договоров тоже бесплатны, но с дневным лимитом вопросов ИИ. Платные тарифы появятся позже.</p>
      </header>

      <div className="flex flex-col gap-3">
        <TariffCards plans={list} />
        {!exact && <p className="text-sm text-text-2">Лимиты показаны по умолчанию: точные значения сейчас недоступны и могут отличаться.</p>}
      </div>

      <section aria-labelledby="compare-title" className="flex flex-col gap-4">
        <h2 id="compare-title" className="font-display text-2xl font-bold">Сравнение тарифов</h2>
        <div role="region" aria-labelledby="compare-title" tabIndex={0} className="overflow-x-auto rounded-2xl border border-line bg-surface focus-visible:ring-4 focus-visible:ring-ai/20 focus-visible:outline-none" data-testid="tariff-compare">
          <table className="w-full min-w-[640px] border-collapse text-left text-[15px]">
            <thead>
              <tr>
                <th scope="col" className="h-12 border-b border-line bg-surface-2/50 px-4 text-[13px] font-medium text-text-2">Возможность</th>
                {list.map((p) => <th key={p.id} scope="col" className="h-12 border-b border-line bg-surface-2/50 px-4 text-[13px] font-medium text-text-2">{p.name}</th>)}
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.label}>
                  <th scope="row" className="border-b border-line px-4 py-3 font-medium [tr:last-child_&]:border-b-0">{r.label}</th>
                  {r.values.map((v, i) => <td key={i} className={`border-b border-line px-4 py-3 [tr:last-child_&]:border-b-0 ${i > 0 ? "text-text-2" : ""}`}>{v}</td>)}
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p className="text-sm text-text-2">Состав и цены платных тарифов уточняются.</p>
      </section>

      <section aria-labelledby="tariff-faq" className="flex max-w-3xl flex-col gap-3">
        <h2 id="tariff-faq" className="font-display text-2xl font-bold">Вопросы</h2>
        {faq.map(([q, a]) => (
          <details key={q} className="group rounded-2xl border border-line bg-surface px-5">
            <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 font-semibold [&::-webkit-details-marker]:hidden">
              {q}
              <span aria-hidden className="grid size-7 shrink-0 place-items-center rounded-full bg-surface-2 transition-transform group-open:rotate-45">+</span>
            </summary>
            <p className="pb-5 text-text-2">{a}</p>
          </details>
        ))}
      </section>
    </div>
  );
}
