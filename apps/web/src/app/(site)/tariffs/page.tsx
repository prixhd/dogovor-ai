import type { Metadata } from "next";
import { BadgePercent } from "lucide-react";
import { TariffCards } from "@/components/tariffs/TariffCards";
import { compareRows, defaultLimits, plans, type Limits } from "@/lib/tariffs";

export const metadata: Metadata = {
  title: "Тарифы",
  description: "Сейчас всё бесплатно: конструктор документов, скачивание DOCX, ИИ-помощник с дневным лимитом и проверка договоров.",
};

// Limits come from the API at request time, so the page never disagrees with the server.
export const dynamic = "force-dynamic";

async function fetchLimits(): Promise<Limits> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const res = await fetch(`${base}/ai/limits`, { next: { revalidate: 300 } });
    if (!res.ok) return defaultLimits;
    return { ...defaultLimits, ...((await res.json()) as Partial<Limits>) };
  } catch {
    return defaultLimits;
  }
}

const faq = [
  ["Когда появятся платные тарифы?", "Сейчас сервис полностью бесплатный. Платные тарифы появятся позже; их состав и цены мы сначала покажем здесь."],
  ["Что будет с бесплатным тарифом?", "Он останется: шаблоны, скачивание DOCX и ИИ-помощник с дневным лимитом будут доступны бесплатно."],
  ["Что делать, если лимит ИИ закончился?", "Лимит обновляется каждый день. Конструктор и скачивание документов работают без ограничений."],
];

export default async function TariffsPage() {
  const limits = await fetchLimits();
  const rows = compareRows(limits);
  const names = plans(limits).map((p) => p.name);
  return (
    <div className="mx-auto flex max-w-[1240px] flex-col gap-12 px-4 py-10 sm:px-6 lg:py-14">
      <header className="flex max-w-3xl flex-col gap-4">
        <span className="inline-flex items-center gap-2 self-start rounded-full bg-surface-2 px-3 py-1.5 text-[13px] font-medium"><BadgePercent className="size-4 text-accent" />Тарифы</span>
        <h1 className="font-display text-4xl font-extrabold tracking-tight sm:text-5xl">Сейчас всё бесплатно</h1>
        <p className="text-lg text-text-2">Конструктор, скачивание DOCX, ИИ-помощник и проверка договоров работают бесплатно с дневным лимитом вопросов ИИ. Платные тарифы появятся позже.</p>
      </header>

      <TariffCards plans={plans(limits)} />

      <section aria-labelledby="compare-title" className="flex flex-col gap-4">
        <h2 id="compare-title" className="font-display text-2xl font-bold">Сравнение тарифов</h2>
        <div className="overflow-x-auto rounded-2xl border border-line bg-surface" data-testid="tariff-compare">
          <table className="w-full min-w-[640px] border-collapse text-left text-[15px]">
            <thead>
              <tr>
                <th className="h-12 border-b border-line bg-surface-2/50 px-4 text-[13px] font-medium text-text-2">Возможность</th>
                {names.map((n) => <th key={n} className="h-12 border-b border-line bg-surface-2/50 px-4 text-[13px] font-medium text-text-2">{n}</th>)}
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
              <span className="grid size-7 shrink-0 place-items-center rounded-full bg-surface-2 transition-transform group-open:rotate-45">+</span>
            </summary>
            <p className="pb-5 text-text-2">{a}</p>
          </details>
        ))}
      </section>
    </div>
  );
}
