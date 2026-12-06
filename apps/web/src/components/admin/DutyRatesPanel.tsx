"use client";

import { useCallback, useEffect, useState } from "react";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { cn } from "@/lib/cn";
import { courtRateRows, type CourtRates, type DutyRates } from "@/lib/duty";

type RatesState = {
  ours: DutyRates;
  seen: CourtRates | null;
  status: "ok" | "mismatch" | "check_failed";
  failCount: number;
  checkedAt: string | null;
  seenAt: string | null;
  confirmedAt: string | null;
};

const when = (iso: string) => new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit" });

function statusTag(s: RatesState) {
  if (s.status === "ok") return <Tag tone="green">Совпадают</Tag>;
  if (s.status === "mismatch") return <Tag tone="amber">Изменились — калькулятор предупреждает людей</Tag>;
  return <Tag tone="amber">Проверка не удалась ({s.failCount} раз подряд)</Tag>;
}

/** The arbitration court's duty rates: ours next to what the daily check
 *  read on the court's calculator. Applying takes exactly the shown read. */
export function DutyRatesPanel() {
  const toast = useToast();
  const [state, setState] = useState<RatesState | null>(null);
  const [site, setSite] = useState("msk.arbitr.ru");
  const [calcUrl, setCalcUrl] = useState("https://msk.arbitr.ru/process/duty/calc");
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    () =>
      api<{ state: RatesState; site: string; courtCalcUrl: string }>("/admin/duty-rates")
        .then((d) => {
          setState(d.state);
          setSite(d.site);
          setCalcUrl(d.courtCalcUrl);
        })
        .catch((e) => toast(e instanceof Error ? e.message : "Ошибка", "error")),
    [toast],
  );
  useEffect(() => {
    load();
  }, [load]);

  const apply = async () => {
    if (!state) return;
    setBusy(true);
    try {
      await api("/admin/duty-rates/confirm", { method: "POST", json: { seenAt: state.seenAt } });
      setConfirm(false);
      toast("Ставки суда применены: калькулятор и ИИ считают по ним", "success");
      await load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось применить", "error");
      if (e instanceof ApiError && e.code === "rates_stale") {
        setConfirm(false);
        await load();
      }
    } finally {
      setBusy(false);
    }
  };

  const rows = state ? courtRateRows(state.ours, state.seen) : [];
  return (
    <section aria-labelledby="duty-rates-title" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-5">
      <div className="flex flex-wrap items-center gap-3">
        <h2 id="duty-rates-title" className="font-display text-lg font-bold">Ставки арбитражного суда</h2>
        {state && statusTag(state)}
        {state && (
          <span className="text-caption text-text-2">
            {site} · {state.checkedAt ? `проверено ${when(state.checkedAt)}` : "ещё не проверялось"}
            {state.confirmedAt ? ` · применено ${when(state.confirmedAt)}` : ""}
          </span>
        )}
      </div>
      <p className="max-w-3xl text-sm text-text-2">
        Калькулятор пошлины и ИИ считают по этим ставкам. Раз в сутки сервер читает ставки из{" "}
        <a href={calcUrl} target="_blank" rel="noopener noreferrer" className="underline underline-offset-4">калькулятора суда</a>. Если они другие, людям показывается предупреждение, а здесь — что изменилось; сами ставки меняются, только когда вы их примените. Ставки судов общей юрисдикции суд не показывает: их меняет разработчик.
      </p>
      {!state ? (
        <Skeleton className="h-64" />
      ) : (
        <Table aria-label="Ставки: у нас и у суда">
          <thead>
            <tr>
              <Th>Что</Th>
              <Th>У нас</Th>
              <Th>У суда</Th>
            </tr>
          </thead>
          <tbody>
            {rows.map((r) => (
              <tr key={r.label} data-diff={r.diff ? "true" : "false"} className={cn(r.diff && "bg-tag-amber/60")}>
                <Td className="font-medium">{r.label}</Td>
                <Td>{r.ours}</Td>
                <Td>{r.seen}</Td>
              </tr>
            ))}
          </tbody>
        </Table>
      )}
      {/* Whenever the server says the rates differ: a difference finer than
          the rounded rows show still needs an admin to apply it. */}
      {state?.seen && state.status === "mismatch" && (
        <Button className="self-start" onClick={() => setConfirm(true)}>Применить ставки суда</Button>
      )}
      <Modal
        open={confirm}
        onClose={() => setConfirm(false)}
        title="Применить ставки суда?"
        footer={<><Button variant="ghost" onClick={() => setConfirm(false)}>Отмена</Button><Button loading={busy} onClick={apply}>Применить</Button></>}
      >
        <p className="text-text-2">Калькулятор, ИИ и квитанция сразу начнут считать пошлину в арбитражный суд по ставкам, прочитанным на сайте {site}. Сверьте выделенные строки с калькулятором суда и с законом перед тем, как применить.</p>
      </Modal>
    </section>
  );
}
