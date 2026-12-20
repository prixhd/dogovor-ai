"use client";

import { useEffect, useState } from "react";
import { Bot, FileText, IdCard, Users } from "lucide-react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Skeleton } from "@/components/ui/Card";
import { api } from "@/lib/api";
import { aiMonthRows, budgetWithoutPrice, ceilingUsed, type AIMonth } from "@/lib/aiMonth";
import { cn } from "@/lib/cn";
import { Glider } from "@/components/ui/Glider";

type Stats = {
  totals: { users: number; documents: number; parties: number; aiToday: number };
  days: { day: string; registrations: number; documents: number; aiRequests: number }[];
  aiMonth?: AIMonth;
  pilot?: PilotStats;
  aiFeedback?: AIFeedback;
};
type PilotStats = {
  questionnaires: number; completed: number; exported: number;
  fromAI: number; aiDrafted: number; medianSeconds: number | null;
};

type AIFeedback = { up: number; down: number; reasons: Record<string, number>; norms: { ref: string; down: number }[] };

const reasonLabels: Record<string, string> = {
  wrong: "Ошибка по существу",
  no_norms: "Нет ссылок на закон",
  refused: "Зря отказал",
  unclear: "Непонятно",
  other: "Другое",
};
type Metric = "registrations" | "documents" | "aiRequests";

const metrics: { id: Metric; label: string }[] = [
  { id: "registrations", label: "Регистрации" },
  { id: "documents", label: "Документы" },
  { id: "aiRequests", label: "ИИ-запросы" },
];
const dayFmt = new Intl.DateTimeFormat("ru-RU", { day: "numeric", month: "short" });

export default function AdminOverview() {
  return (
    <SectionGuard section="overview">
      <Overview />
    </SectionGuard>
  );
}

function Overview() {
  const [days, setDays] = useState(30);
  const [metric, setMetric] = useState<Metric>("registrations");
  const [st, setSt] = useState<Stats | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const request = new AbortController();
    setSt(null);
    setError("");
    api<Stats>(`/admin/stats?days=${days}`, { signal: request.signal })
      .then((stats) => { if (!request.signal.aborted) setSt(stats); })
      .catch((e) => { if (!request.signal.aborted) setError(e instanceof Error ? e.message : "Ошибка"); });
    return () => request.abort();
  }, [days]);

  const cards = st && [
    { label: "Пользователи", value: st.totals.users, icon: Users },
    { label: "Документы", value: st.totals.documents, icon: FileText },
    { label: "Карточки", value: st.totals.parties, icon: IdCard },
    { label: "ИИ сегодня", value: st.totals.aiToday, icon: Bot },
  ];
  const max = Math.max(1, ...(st?.days.map((d) => d[metric]) ?? [1]));
  const sum = st?.days.reduce((a, d) => a + d[metric], 0) ?? 0;

  return (
    <>
      <AdminPageHead
        title="Обзор"
        crumb="Обзор"
        actions={
          <div className="relative flex items-center gap-1 rounded-xl bg-surface-2/70 p-1" role="group" aria-label="Период">
            <Glider className="rounded-lg bg-surface shadow-soft" />
            {[7, 30, 90].map((d) => (
              <button key={d} onClick={() => setDays(d)} aria-pressed={days === d} className={cn("relative h-9 rounded-lg px-3 text-sm font-medium transition-colors", days === d ? "text-text" : "text-text-2 hover:text-text")}>{d} дн.</button>
            ))}
          </div>
        }
      />
      <div className="flex flex-col gap-6 px-5 py-6 sm:px-8">
        {error && <p role="alert" className="rounded-xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">{error}</p>}
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4" data-testid="admin-totals">
          {cards
            ? cards.map((c) => (
                <div key={c.label} className="flex items-center gap-4 rounded-2xl border border-line p-5">
                  <span className="grid size-11 place-items-center rounded-xl bg-surface-2"><c.icon className="size-5" /></span>
                  <div>
                    <p className="text-sm text-text-2">{c.label}</p>
                    <p className="font-display text-2xl font-bold tabular-nums">{c.value.toLocaleString("ru-RU")}</p>
                  </div>
                </div>
              ))
            : [0, 1, 2, 3].map((i) => <Skeleton key={i} className="h-[86px] rounded-2xl" />)}
        </div>
        {st?.pilot && <PilotCard stats={st.pilot} />}
        {st?.aiMonth && <AIMonthCard m={st.aiMonth} />}
        {st?.aiFeedback && <AIFeedbackCard f={st.aiFeedback} days={days} />}
        <section aria-labelledby="chart-title" className="rounded-2xl border border-line p-5">
          <div className="mb-5 flex flex-wrap items-center gap-3">
            <h2 id="chart-title" className="font-display font-bold">Активность по дням</h2>
            <span className="text-sm text-text-2">всего за период: <b className="text-text">{sum}</b></span>
            <div className="ml-auto flex gap-1.5" role="group" aria-label="Показатель">
              {metrics.map((m) => (
                <button key={m.id} onClick={() => setMetric(m.id)} aria-pressed={metric === m.id} className={cn("h-8 rounded-full border px-3 text-caption", metric === m.id ? "border-text bg-text text-bg" : "border-line text-text-2 hover:text-text")}>{m.label}</button>
              ))}
            </div>
          </div>
          {st ? (
            <div className="flex h-48 items-end gap-[3px]" role="img" aria-label={`График: ${metrics.find((m) => m.id === metric)?.label}, ${sum} за ${days} дн.`}>
              {st.days.map((d) => (
                <div key={d.day} className="group relative flex h-full flex-1 items-end">
                  <div className="w-full rounded-t bg-accent/80 transition-colors group-hover:bg-accent" style={{ height: `${Math.max(2, (d[metric] / max) * 100)}%` }} />
                  <span className="pointer-events-none absolute -top-8 left-1/2 z-10 hidden -translate-x-1/2 whitespace-nowrap rounded-lg bg-text px-2 py-1 text-xs text-bg group-hover:block">
                    {dayFmt.format(new Date(d.day))}: {d[metric]}
                  </span>
                </div>
              ))}
            </div>
          ) : (
            <Skeleton className="h-48" />
          )}
          {st && (
            <div className="mt-2 flex justify-between text-xs text-text-2">
              <span>{dayFmt.format(new Date(st.days[0].day))}</span>
              <span>{dayFmt.format(new Date(st.days[st.days.length - 1].day))}</span>
            </div>
          )}
        </section>
      </div>
    </>
  );
}

/** This month's AI spending against the ceilings set on the server. */
function PilotCard({ stats }: { stats: PilotStats }) {
  const count = (n: number) => n.toLocaleString("ru-RU");
  const share = (n: number) => stats.questionnaires
    ? `${count(n)} из ${count(stats.questionnaires)} · ${Math.round(n * 100 / stats.questionnaires)}%`
    : "—";
  const minutes = stats.medianSeconds === null ? null : stats.medianSeconds / 60;
  const rows = [
    ["Начали анкету", count(stats.questionnaires)],
    ["Заполнили и сохранили", share(stats.completed)],
    ["Выгрузили документ", share(stats.exported)],
    ["Начали анкету из чата", count(stats.fromAI)],
    ["Документы, составленные ИИ", count(stats.aiDrafted)],
    ["Медиана до готового документа", minutes === null ? "—" : minutes < 1 ? "меньше минуты" : `${count(Math.round(minutes))} мин`],
  ];
  return <section aria-labelledby="pilot-title" className="rounded-2xl border border-line p-5">
    <h2 id="pilot-title" className="font-display font-bold">Показатели пилота</h2>
    <p className="mt-1 text-sm text-text-2">По документам, начатым за выбранный период. Время считается от первого сохранения анкеты.</p>
    <dl className="mt-4 grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
      {rows.map(([label, value]) => <div key={label}>
        <dt className="text-sm text-text-2">{label}</dt>
        <dd className="font-medium tabular-nums">{value}</dd>
      </div>)}
    </dl>
  </section>;
}

function AIMonthCard({ m }: { m: AIMonth }) {
  const used = ceilingUsed(m);
  return (
    <section aria-labelledby="ai-month-title" data-testid="admin-ai-month" className="rounded-2xl border border-line p-5">
      <h2 id="ai-month-title" className="font-display font-bold">ИИ за этот месяц</h2>
      <dl className="mt-3 grid gap-3 sm:grid-cols-2 xl:grid-cols-4">
        {aiMonthRows(m).map((r) => (
          <div key={r.label}>
            <dt className="text-sm text-text-2">{r.label}</dt>
            <dd className="font-medium tabular-nums">{r.value}</dd>
          </div>
        ))}
      </dl>
      <p className="mt-3 text-sm text-text-2">Расход рассчитан по тарифу сервиса и может включать оценки. Резервы учитываются при проверке лимита отдельно от расхода.</p>
      {!!m.pendingCount && <p role="status" className="mt-2 text-sm">Запросов без итогового расчёта за 15 минут — {m.pendingCount}. Сверьте списания с провайдером.</p>}
      {m.invalidSetting && <p role="alert" className="mt-3 text-sm text-danger">Проверьте настройку {m.invalidSetting}. Запросы к ИИ приостановлены.</p>}
      {!m.invalidSetting && budgetWithoutPrice(m) && (
        <p role="alert" className="mt-3 text-sm text-danger">Задан лимит в рублях, но не задана цена (AI_PRICE_RUB_PER_1K_TOKENS): запросы к ИИ приостановлены.</p>
      )}
      {m.invalidSetting ? null : used === null ? (
        <p className="mt-3 text-sm text-text-2">Месячный лимит не задан (AI_MONTHLY_BUDGET_RUB, AI_MONTHLY_TOKEN_LIMIT).</p>
      ) : (
        <div className="mt-4">
          <div className="h-2 overflow-hidden rounded-full bg-surface-2" role="progressbar" aria-label="Использовано от лимита" aria-valuenow={used} aria-valuemin={0} aria-valuemax={100}>
            <div className={cn("h-full rounded-full", used >= 90 ? "bg-danger" : "bg-ai")} style={{ width: `${used}%` }} />
          </div>
          <p className="mt-1 text-sm text-text-2">Занято {used}% лимита с учётом резервов</p>
        </div>
      )}
    </section>
  );
}

/** Ratings of AI chat answers for the period: what to improve first. */
function AIFeedbackCard({ f, days }: { f: AIFeedback; days: number }) {
  const reasons = Object.entries(f.reasons).sort((a, b) => b[1] - a[1]);
  return (
    <section aria-labelledby="ai-feedback-title" data-testid="admin-ai-feedback" className="rounded-2xl border border-line p-5">
      <h2 id="ai-feedback-title" className="font-display font-bold">Оценки ответов ИИ за {days} дн.</h2>
      {f.up + f.down === 0 ? (
        <p className="mt-3 text-sm text-text-2">Оценок пока нет.</p>
      ) : (
        <div className="mt-3 grid gap-4 sm:grid-cols-3">
          <dl className="flex gap-6">
            <div>
              <dt className="text-sm text-text-2">Полезно</dt>
              <dd className="font-medium tabular-nums">{f.up}</dd>
            </div>
            <div>
              <dt className="text-sm text-text-2">Бесполезно</dt>
              <dd className="font-medium tabular-nums">{f.down}</dd>
            </div>
          </dl>
          <div>
            <p className="text-sm text-text-2">Почему бесполезно</p>
            <ul className="mt-1 text-sm">
              {reasons.length === 0 && <li className="text-text-2">Причины не указаны</li>}
              {reasons.map(([id, n]) => (
                <li key={id} className="tabular-nums">{reasonLabels[id] ?? id}: {n}</li>
              ))}
            </ul>
          </div>
          <div>
            <p className="text-sm text-text-2">Нормы в плохих ответах</p>
            <ul className="mt-1 text-sm">
              {f.norms.length === 0 && <li className="text-text-2">Нет</li>}
              {f.norms.map((n) => (
                <li key={n.ref} className="tabular-nums">{n.ref}: {n.down}</li>
              ))}
            </ul>
          </div>
        </div>
      )}
    </section>
  );
}
