"use client";

import { dutyWarning } from "@/lib/duty";
import { useEffect, useState } from "react";
import { ExternalLink, Printer } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { CopyBlock } from "@/components/ui/CopyBlock";
import type { Party } from "@/lib/duty";
import { courtInvoiceUrl, fetchRequisites, fillPurpose, paymentOrderUrl, slipCourts, slipMoney as money, type RequisitesAnswer, type SlipCourt } from "@/lib/dutySlip";
const day = (iso: string) => new Date(iso).toLocaleDateString("ru-RU");

const field = "h-11 rounded-xl border border-line bg-bg px-3 text-sm outline-none focus:border-accent/60 focus:ring-4 focus:ring-accent/10";

function Input({ label, value, onChange }: { label: string; value: string; onChange: (v: string) => void }) {
  return (
    <label className="flex flex-col gap-1.5 text-sm">
      {label}
      <input value={value} onChange={(e) => onChange(e.target.value.slice(0, 200))} className={field} autoComplete="off" />
    </label>
  );
}

/** One half of the paper form: «Извещение» or «Квитанция». */
function SlipHalf({ title, rows }: { title: string; rows: [string, string][] }) {
  return (
    <div className="grid grid-cols-[7rem_minmax(0,1fr)] border-b border-black/70 last:border-b-0 sm:grid-cols-[9rem_minmax(0,1fr)]">
      <div className="flex flex-col justify-between border-r border-black/70 p-2 text-xs font-semibold">
        <span>{title}</span>
        <span className="font-normal">Кассир</span>
      </div>
      <dl className="grid grid-cols-[minmax(0,10rem)_minmax(0,1fr)] gap-x-3 gap-y-1 p-2 text-xs">
        {rows.map(([k, v]) => (
          <div key={k} className="contents">
            <dt className="text-black/60">{k}</dt>
            <dd className="break-words font-medium">{v || " "}</dd>
          </div>
        ))}
      </dl>
    </div>
  );
}

/** The payment slip for the Moscow or Moscow region arbitration court.
 *  Nothing typed here leaves the browser: the API is asked only for the
 *  court's requisites. A person gets the paper form to print; an
 *  organisation pays by a payment order and gets the requisites to copy. */
export function DutySlip({ court, duty, amount, party, rateWarning }: { rateWarning?: string; court: SlipCourt; duty: number; amount: number | null; party: Party }) {
  const [answer, setAnswer] = useState<RequisitesAnswer | null>(null);
  const [error, setError] = useState(false);
  const [payer, setPayer] = useState("");
  const [address, setAddress] = useState("");
  const [defendant, setDefendant] = useState("");
  const [subject, setSubject] = useState("");
  const [caseNo, setCaseNo] = useState("");

  useEffect(() => {
    let live = true;
    setAnswer(null);
    setError(false);
    fetchRequisites(court).then(
      (a) => live && setAnswer(a),
      () => live && setError(true),
    );
    return () => {
      live = false;
    };
  }, [court]);

  const courtName = slipCourts.find(([c]) => c === court)![1];
  const courtSlip = courtInvoiceUrl(court, duty, amount);
  if (error || (answer && !answer.available) || (answer && !answer.requisites)) {
    return (
      <div data-testid="duty-slip" className="flex flex-col gap-2 rounded-2xl border border-line bg-surface p-5 text-sm">
        <p>{error ? "Не удалось загрузить реквизиты." : dutyWarning(answer?.verification, "Реквизиты") || "Квитанция временно недоступна."} Квитанцию можно заполнить на сайте суда:</p>
        <a href={courtSlip} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 self-start font-semibold text-accent-text underline underline-offset-4">
          Квитанция на сайте суда <ExternalLink className="size-4" aria-hidden />
        </a>
      </div>
    );
  }
  if (!answer) return <div data-testid="duty-slip" className="h-40 animate-pulse rounded-2xl bg-surface-2" aria-busy="true" />;

  const warning = dutyWarning(answer.verification, "Реквизиты");
  const r = answer.requisites!;
  const purpose = fillPurpose(r.purpose, { defendant, subject, caseNo });
  const hasBlanks = r.purpose.includes("(");
  const bankRows: [string, string][] = [
    ["Получатель", r.payee],
    ["ИНН", r.inn],
    ["КПП", r.kpp],
    ["Счёт получателя", r.account],
    ["Банк получателя", r.bank],
    ["БИК", r.bik],
    ["Корр. счёт", r.corrAccount],
    ["ОКТМО", r.oktmo],
    ["КБК", r.kbk],
  ];
  const slipRows: [string, string][] = [
    ...bankRows,
    ["Плательщик (ФИО)", payer],
    ["Адрес плательщика", address],
    ["Наименование платежа", purpose],
    ...(amount ? ([["Цена иска", money(amount)]] as [string, string][]) : []),
    ["Сумма пошлины", money(duty)],
    ["Итого", money(duty)],
    ["Дата", ""],
    ["Подпись плательщика", ""],
  ];

  return (
    <div data-testid="duty-slip" className="duty-slip flex flex-col gap-4 rounded-2xl border border-line bg-surface p-5">
      <div className="flex flex-col gap-1 text-sm print:hidden">
        <p className="font-semibold">Квитанция: {courtName}</p>
        <p className="text-text-2">
          {warning || "Реквизиты совпали."} Источник — {answer.site}. {answer.matchedAt && `Последнее совпадение — ${day(answer.matchedAt)}.`} Проверьте реквизиты перед оплатой.
        </p>
        <a href={courtSlip} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 self-start font-semibold text-accent-text underline underline-offset-4">
          Квитанция на сайте суда <ExternalLink className="size-4" aria-hidden />
        </a>
      </div>

      {hasBlanks && (
        <div className="grid gap-3 sm:grid-cols-3 print:hidden">
          <Input label="Ответчик" value={defendant} onChange={setDefendant} />
          <Input label="Предмет спора" value={subject} onChange={setSubject} />
          <Input label="Номер дела (при доплате)" value={caseNo} onChange={setCaseNo} />
        </div>
      )}

      {party === "org" ? (
        <div className="flex flex-col gap-2">
          <p className="text-sm text-text-2">Организация платит платёжным поручением со своего счёта. Скопируйте реквизиты в банк:</p>
          {[...bankRows, ["Назначение платежа", purpose] as [string, string], ["Сумма", money(duty)] as [string, string]].map(([k, v]) => (
            <CopyBlock key={k} label={k} value={v} compact wrap />
          ))}
          <a href={paymentOrderUrl(court)} target="_blank" rel="noopener noreferrer" className="inline-flex items-center gap-1 self-start text-sm font-semibold text-accent-text underline underline-offset-4">
            Образец платёжного поручения <ExternalLink className="size-4" aria-hidden />
          </a>
        </div>
      ) : (
        <>
          <div className="grid gap-3 sm:grid-cols-2 print:hidden">
            <Input label="ФИО плательщика" value={payer} onChange={setPayer} />
            <Input label="Адрес плательщика" value={address} onChange={setAddress} />
          </div>
          <div data-testid="duty-slip-print" className="print-slip overflow-x-auto rounded-lg bg-white text-black">
            <p className="px-2 py-1 text-xs font-semibold">Государственная пошлина · {courtName}</p>
            <div className="min-w-[34rem] border border-black/70">
              {(warning || rateWarning) && <p className="p-2 text-xs">{rateWarning} {warning} Проверьте сумму и реквизиты перед оплатой.</p>}
              <SlipHalf title="Извещение" rows={slipRows} />
              <SlipHalf title="Квитанция" rows={slipRows} />
            </div>
          </div>
          <div className="flex flex-wrap items-center gap-2 print:hidden">
            <Button onClick={() => window.print()}>
              <Printer className="size-4" aria-hidden />
              Распечатать
            </Button>
            <Button variant="secondary" onClick={() => window.print()}>Скачать PDF</Button>
            <span className="text-caption text-text-2">Для PDF выберите в окне печати «Сохранить как PDF».</span>
          </div>
        </>
      )}
    </div>
  );
}
