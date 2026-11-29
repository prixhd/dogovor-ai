"use client";

import { useEffect, useState } from "react";
import { Calculator as CalcIcon, Copy, Download } from "lucide-react";
import { MoveList, type MoveRow } from "./MoveList";
import { ResultTable } from "./ResultTable";
import { Button } from "@/components/ui/Button";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { currentRate, formatDate, formatRate, formatRub, isRub, resultText, type CalcResult } from "@/lib/calc";

const first = "2016-08-01";
// «Today» in Moscow, as the server checks it.
const today = () => new Intl.DateTimeFormat("en-CA", { timeZone: "Europe/Moscow" }).format(new Date());

type Rates = { rates: { from: string; rate: string }[]; checked: string; editedAt?: string };
type Req = { amount: string; from: string; to: string; payments: { date: string; amount: string }[]; increases: { date: string; amount: string }[]; excludeMoratorium: boolean };

/** Where the rates come from; honest after admin edits (same wording as the DOCX). */
function ratesNote(r: Rates | null): string {
  let note = "ключевая ставка Банка России, источник cbr.ru";
  if (r?.checked) note += `, сверено на ${formatDate(r.checked)}`;
  if (r?.editedAt) note += `; изменены администратором ${formatDate(r.editedAt)}`;
  return note;
}

/** Art. 395 calculator: form on the left, result on the right. */
export function Calculator() {
  const toast = useToast();
  const [amount, setAmount] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [untilToday, setUntilToday] = useState(true);
  const [payments, setPayments] = useState<MoveRow[]>([]);
  const [increases, setIncreases] = useState<MoveRow[]>([]);
  const [moratorium, setMoratorium] = useState(false);
  const [busy, setBusy] = useState("");
  const [error, setError] = useState("");
  // The request that produced the result on screen: DOCX and copy use it, so
  // editing the form afterwards never makes the file differ from the screen.
  const [result, setResult] = useState<{ r: CalcResult; req: Req } | null>(null);
  const [rates, setRates] = useState<Rates | null>(null);

  useEffect(() => {
    api<Rates>("/calc/rates").then(setRates).catch(() => {});
  }, []);

  const end = untilToday ? today() : to;
  const body = (): Req => ({
    amount,
    from,
    to: end,
    payments: payments.filter((p) => p.date || p.amount).map(({ date, amount }) => ({ date, amount })),
    increases: increases.filter((p) => p.date || p.amount).map(({ date, amount }) => ({ date, amount })),
    excludeMoratorium: moratorium,
  });
  // Quick checks in the browser; the server checks everything again.
  const check = (): string => {
    if (!isRub(amount)) return "Укажите сумму долга от 0,01 до 10 000 000 000 ₽, например 150000 или 150 000,50";
    if (!from || !end) return "Укажите даты начала и окончания просрочки";
    if (from < first) return "Калькулятор считает проценты по ключевой ставке с 01.08.2016: укажите дату начала не раньше";
    if (from > end) return "Дата начала просрочки позже даты окончания";
    for (const m of [...payments, ...increases]) if ((m.date || m.amount) && (!m.date || !isRub(m.amount))) return "Проверьте даты и суммы оплат и увеличений долга";
    return "";
  };

  const run = async () => {
    const err = check();
    setError(err);
    if (err) return;
    setBusy("calc");
    try {
      const b = body();
      setResult({ r: await api<CalcResult>("/calc/395", { method: "POST", json: b }), req: b });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Не удалось рассчитать. Попробуйте ещё раз");
      setResult(null);
    } finally {
      setBusy("");
    }
  };
  const docx = async () => {
    if (!result) return;
    setBusy("docx");
    try {
      const blob = await api<Blob>("/calc/395.docx", { method: "POST", json: result.req });
      const url = URL.createObjectURL(blob);
      Object.assign(document.createElement("a"), { href: url, download: "Расчёт по ст. 395.docx" }).click();
      setTimeout(() => URL.revokeObjectURL(url), 1000);
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось скачать", "error");
    } finally {
      setBusy("");
    }
  };
  const copy = async () => {
    if (!result) return;
    const text = resultText(result.r, { ...result.req, ratesNote: ratesNote(rates) });
    try {
      await navigator.clipboard.writeText(text);
      toast("Расчёт скопирован", "success");
    } catch {
      // No Clipboard API (http, old browsers): copy through a hidden textarea.
      const ta = Object.assign(document.createElement("textarea"), { value: text });
      ta.style.position = "fixed";
      ta.style.opacity = "0";
      document.body.appendChild(ta);
      ta.select();
      const ok = document.execCommand("copy");
      ta.remove();
      toast(ok ? "Расчёт скопирован" : "Не удалось скопировать: выделите таблицу вручную", ok ? "success" : "error");
    }
  };

  const last = rates ? currentRate(rates.rates, today()) : undefined;
  const input = "h-11 w-full rounded-xl border border-line bg-bg px-3 outline-none focus:border-ai focus:ring-4 focus:ring-ai/15 disabled:opacity-60";
  return (
    <div className="grid gap-8 lg:grid-cols-[400px_minmax(0,1fr)]">
      <form
        onSubmit={(e) => {
          e.preventDefault();
          run();
        }}
        className="flex flex-col gap-5 rounded-3xl border border-line bg-surface p-5 shadow-soft sm:p-6"
        noValidate
      >
        <div className="flex flex-col gap-1.5">
          <label htmlFor="calc-amount" className="text-sm font-medium">Сумма долга, ₽</label>
          <input id="calc-amount" inputMode="decimal" autoComplete="off" placeholder="Например, 150 000" value={amount} onChange={(e) => setAmount(e.target.value)} className={input} />
        </div>
        <div className="grid gap-3 sm:grid-cols-2">
          <div className="flex flex-col gap-1.5">
            <label htmlFor="calc-from" className="text-sm font-medium">Начало просрочки</label>
            <input id="calc-from" type="date" min={first} max={today()} value={from} onChange={(e) => setFrom(e.target.value)} className={input} />
          </div>
          <div className="flex flex-col gap-1.5">
            <label htmlFor="calc-to" className="text-sm font-medium">Окончание</label>
            <input id="calc-to" type="date" min={from || first} max={today()} value={untilToday ? today() : to} disabled={untilToday} onChange={(e) => setTo(e.target.value)} className={input} />
          </div>
        </div>
        <label className="-mt-2 flex items-center gap-2 text-sm">
          <input type="checkbox" checked={untilToday} onChange={(e) => setUntilToday(e.target.checked)} className="size-4 accent-[var(--ai-strong)]" />
          По сегодняшний день
        </label>
        <MoveList kind="pay" title="Частичные оплаты" hint="День оплаты ещё считается с прежним долгом." rows={payments} onChange={setPayments} min={from || first} max={end || today()} />
        <MoveList kind="inc" title="Увеличение долга" hint="Новая сумма считается с указанного дня." rows={increases} onChange={setIncreases} min={from || first} max={end || today()} />
        <label className="flex items-start gap-2 text-sm">
          <input type="checkbox" checked={moratorium} onChange={(e) => setMoratorium(e.target.checked)} className="mt-0.5 size-4 accent-[var(--ai-strong)]" />
          <span>Исключить период 01.04.2022 – 01.10.2022 (мораторий)<span className="block text-xs text-text-2">Флажок убирает этот период из расчёта. Нужно ли это для вашего долга, уточните у юриста.</span></span>
        </label>
        {error && <p role="alert" className="rounded-xl bg-[#fde3df] px-3 py-2 text-sm text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]">{error}</p>}
        <Button type="submit" loading={busy === "calc"}><CalcIcon className="size-4" />Рассчитать</Button>
      </form>

      <section aria-label="Результат расчёта" className="flex min-w-0 flex-col gap-5">
        {result ? (
          <>
            <div className="grid gap-3 sm:grid-cols-2" aria-live="polite">
              <div className="rounded-2xl border border-line bg-surface p-5" data-testid="calc-total">
                <p className="text-sm text-text-2">Проценты по ст. 395 ГК РФ</p>
                <p className="mt-1 font-display text-3xl font-extrabold tracking-tight">{formatRub(result.r.interest)}</p>
              </div>
              <div className="rounded-2xl border border-line bg-surface p-5">
                <p className="text-sm text-text-2">Долг на конец периода</p>
                <p className="mt-1 font-display text-3xl font-extrabold tracking-tight">{formatRub(result.r.debtEnd)}</p>
              </div>
            </div>
            {result.r.periods.length > 0 ? <ResultTable r={result.r} /> : <p className="text-text-2">За этот период проценты не начисляются.</p>}
            <div className="flex flex-wrap gap-2">
              <Button variant="secondary" size="sm" onClick={copy}><Copy className="size-4" />Скопировать расчёт</Button>
              <Button variant="secondary" size="sm" onClick={docx} loading={busy === "docx"}><Download className="size-4" />Скачать DOCX</Button>
            </div>
          </>
        ) : (
          <div className="rounded-3xl border border-dashed border-line bg-surface px-6 py-12 text-text-2">
            Введите сумму и даты просрочки: расчёт появится здесь, по периодам действия ключевой ставки.
          </div>
        )}
        <p className="text-xs leading-relaxed text-text-2">
          Расчёт справочный: по ключевой ставке Банка России, дни считаются включительно, год 365 или 366 дней. Если договор или закон устанавливает другой размер процентов, считайте по нему. Ставки: {ratesNote(rates)}{last ? `; действующая ставка ${formatRate(last.rate)} с ${formatDate(last.from)}` : ""}.
        </p>
      </section>
    </div>
  );
}
