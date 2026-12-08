"use client";

import { useCallback, useEffect, useState } from "react";
import { Plus, Trash2 } from "lucide-react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { Button } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { formatDate, formatRate } from "@/lib/calc";

type Rate = { from: string; rate: string; updatedAt: string };
type Data = { rates: Rate[]; source: string; checked: string; editedAt?: string };

export default function AdminKeyRatesPage() {
  return (
    <SectionGuard section="rates">
      <KeyRates />
    </SectionGuard>
  );
}

function KeyRates() {
  const toast = useToast();
  const [data, setData] = useState<Data | null>(null);
  const [from, setFrom] = useState("");
  const [rate, setRate] = useState("");
  const [busy, setBusy] = useState(false);
  const [confirm, setConfirm] = useState<Rate | null>(null);

  const load = useCallback(() => api<Data>("/admin/key-rates").then(setData).catch((e) => toast(e instanceof Error ? e.message : "Ошибка", "error")), [toast]);
  useEffect(() => {
    load();
  }, [load]);

  const add = async () => {
    setBusy(true);
    try {
      setData(await api<Data>("/admin/key-rates", { method: "POST", json: { from, rate } }));
      toast(`Ставка ${rate}% с ${formatDate(from)} сохранена`, "success");
      setFrom("");
      setRate("");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось сохранить", "error");
    } finally {
      setBusy(false);
    }
  };
  const remove = async (r: Rate) => {
    try {
      await api(`/admin/key-rates/${r.from}`, { method: "DELETE" });
      setConfirm(null);
      toast("Ставка удалена", "success");
      load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось удалить", "error");
    }
  };

  const rows = [...(data?.rates ?? [])].reverse();
  return (
    <>
      <AdminPageHead title="Ключевые ставки" crumb="Ключевые ставки" />
      <div className="flex flex-col gap-6 p-5 sm:p-8">
        <p className="max-w-3xl text-sm text-text-2">Ставки Банка России для калькулятора процентов по ст. 395 ГК РФ. Новую ставку добавляйте с даты, с которой она действует (указана в решении ЦБ). Исходный список сверен с cbr.ru{data?.checked ? ` на ${formatDate(data.checked)}` : ""}{data?.editedAt ? `; последнее изменение в админке ${formatDate(data.editedAt)}` : ""}. Ставку с 01.08.2016 удалить нельзя: с неё начинается расчёт.</p>
        <form
          onSubmit={(e) => {
            e.preventDefault();
            add();
          }}
          className="flex flex-wrap items-end gap-3 rounded-2xl border border-line bg-surface p-4"
        >
          <label className="flex flex-col gap-1 text-sm font-medium">Действует с<input type="date" required min="2016-08-01" value={from} onChange={(e) => setFrom(e.target.value)} className="h-10 rounded-xl border border-line-strong bg-bg px-3 font-normal outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" /></label>
          <label className="flex flex-col gap-1 text-sm font-medium">Ставка, % годовых<input inputMode="decimal" required placeholder="16,5" value={rate} onChange={(e) => setRate(e.target.value)} className="h-10 w-32 rounded-xl border border-line-strong bg-bg px-3 font-normal outline-none focus:border-ai focus:ring-4 focus:ring-ai/15" /></label>
          <Button type="submit" size="sm" loading={busy} disabled={!from || !rate}><Plus className="size-4" />Сохранить ставку</Button>
        </form>
        {!data ? (
          <Skeleton className="h-64" />
        ) : (
          <Table aria-label="Ключевые ставки">
            <thead>
              <tr>
                <Th>Действует с</Th>
                <Th>Ставка</Th>
                <Th><span className="sr-only">Действия</span></Th>
              </tr>
            </thead>
            <tbody>
              {rows.map((r) => (
                <tr key={r.from}>
                  <Td>{formatDate(r.from)}</Td>
                  <Td>{formatRate(r.rate)}</Td>
                  <Td className="text-right">
                    {r.from !== "2016-08-01" && (
                      <button type="button" onClick={() => setConfirm(r)} aria-label={`Удалить ставку с ${formatDate(r.from)}`} className="ml-auto grid size-9 place-items-center rounded-full text-text-2 hover:bg-surface-2 hover:text-danger"><Trash2 className="size-4" /></button>
                    )}
                  </Td>
                </tr>
              ))}
            </tbody>
          </Table>
        )}
      </div>
      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title="Удалить ставку?"
        footer={<><Button variant="ghost" onClick={() => setConfirm(null)}>Отмена</Button><Button variant="danger" onClick={() => confirm && remove(confirm)}>Удалить</Button></>}
      >
        <p className="text-text-2">Ставка {confirm ? `${formatRate(confirm.rate)} с ${formatDate(confirm.from)}` : ""} будет удалена: в расчётах этот период пойдёт по предыдущей ставке.</p>
      </Modal>
    </>
  );
}
