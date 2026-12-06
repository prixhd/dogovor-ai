"use client";

import { useCallback, useEffect, useState } from "react";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { SectionGuard } from "@/components/admin/AdminShell";
import { DutyRatesPanel } from "@/components/admin/DutyRatesPanel";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { Table, Td, Th } from "@/components/ui/Table";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { cn } from "@/lib/cn";
import { slipCourts, type Requisites, type SlipCourt } from "@/lib/dutySlip";

type CourtState = {
  court: SlipCourt;
  site: string;
  ours: Requisites;
  seen: Requisites | null;
  status: "ok" | "mismatch" | "check_failed";
  failCount: number;
  available: boolean;
  checkedAt: string | null;
  seenAt: string | null;
  confirmedAt: string | null;
};

const fields: [keyof Requisites, string][] = [
  ["payee", "Получатель"],
  ["inn", "ИНН"],
  ["kpp", "КПП"],
  ["account", "Счёт получателя"],
  ["bank", "Банк получателя"],
  ["bik", "БИК"],
  ["corrAccount", "Корр. счёт"],
  ["oktmo", "ОКТМО"],
  ["kbk", "КБК"],
  ["purpose", "Назначение платежа"],
];

// The server compares the same way: spaces and letter case do not count.
const same = (a: string, b: string) => a.replace(/\s/g, "").toLowerCase() === b.replace(/\s/g, "").toLowerCase();
const when = (iso: string) => new Date(iso).toLocaleString("ru-RU", { day: "numeric", month: "long", year: "numeric", hour: "2-digit", minute: "2-digit" });

function statusTag(c: CourtState) {
  if (c.status === "ok") return <Tag tone="green">Совпадают</Tag>;
  if (c.status === "mismatch") return <Tag tone="amber">Изменились — квитанция отключена</Tag>;
  return <Tag tone="amber">Проверка не удалась ({c.failCount} раз подряд){c.available ? "" : " — квитанция отключена"}</Tag>;
}

export default function AdminDutyRequisitesPage() {
  return (
    <SectionGuard section="requisites">
      <DutyRequisites />
    </SectionGuard>
  );
}

/** Our payment slip's requisites next to what the daily check read on
 *  each court's own slip. Accepting the court's turns our slip back on. */
function DutyRequisites() {
  const toast = useToast();
  const [courts, setCourts] = useState<CourtState[] | null>(null);
  const [confirm, setConfirm] = useState<CourtState | null>(null);
  const [busy, setBusy] = useState(false);

  const load = useCallback(
    () =>
      api<{ courts: CourtState[] }>("/admin/duty-requisites")
        .then((d) => setCourts(d.courts))
        .catch((e) => toast(e instanceof Error ? e.message : "Ошибка", "error")),
    [toast],
  );
  useEffect(() => {
    load();
  }, [load]);

  const accept = async (c: CourtState) => {
    setBusy(true);
    try {
      // The check the admin saw: a newer one makes the click stale.
      await api(`/admin/duty-requisites/${c.court}/confirm`, { method: "POST", json: { seenAt: c.seenAt } });
      setConfirm(null);
      toast("Реквизиты суда приняты: квитанция снова выдаётся", "success");
      await load();
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось принять", "error");
      if (e instanceof ApiError && e.code === "requisites_stale") {
        setConfirm(null);
        await load();
      }
    } finally {
      setBusy(false);
    }
  };

  // Moscow first, as on the calculator.
  const ordered = courts ? slipCourts.flatMap(([k]) => courts.filter((c) => c.court === k)) : null;
  return (
    <>
      <AdminPageHead title="Реквизиты пошлины" crumb="Реквизиты пошлины" />
      <div className="flex flex-col gap-6 p-5 sm:p-8">
        <p className="max-w-3xl text-sm text-text-2">
          Квитанция на госпошлину в калькуляторе печатает эти реквизиты. Раз в сутки сервер сверяет их с квитанцией на сайте суда. Если реквизиты изменились, квитанция отключается и людям даётся ссылка на квитанцию суда, пока вы не примете новые. Неудачная проверка квитанцию не отключает, пока не случится 3 раза подряд.
        </p>
        {!ordered ? (
          <Skeleton className="h-64" />
        ) : (
          ordered.map((c) => {
            const name = slipCourts.find(([k]) => k === c.court)![1];
            const titleId = `req-${c.court}`;
            return (
              <section key={c.court} aria-labelledby={titleId} className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-5">
                <div className="flex flex-wrap items-center gap-3">
                  <h2 id={titleId} className="font-display text-lg font-bold">{name}</h2>
                  {statusTag(c)}
                  <span className="text-caption text-text-2">
                    {c.site} · {c.checkedAt ? `проверено ${when(c.checkedAt)}` : "ещё не проверялось"}
                    {c.confirmedAt ? ` · принято ${when(c.confirmedAt)}` : ""}
                  </span>
                </div>
                <Table aria-label={`Реквизиты: ${name}`}>
                  <thead>
                    <tr>
                      <Th>Поле</Th>
                      <Th>У нас</Th>
                      <Th>У суда</Th>
                    </tr>
                  </thead>
                  <tbody>
                    {fields.map(([k, label]) => {
                      const diff = !!c.seen && !same(c.ours[k], c.seen[k]);
                      return (
                        <tr key={k} data-diff={diff ? "true" : "false"} className={cn(diff && "bg-tag-amber/60")}>
                          <Td className="font-medium">{label}</Td>
                          <Td className="break-words">{c.ours[k]}</Td>
                          <Td className="break-words">{c.seen ? c.seen[k] : "—"}</Td>
                        </tr>
                      );
                    })}
                  </tbody>
                </Table>
                {c.seen && c.status !== "ok" && fields.some(([k]) => !same(c.ours[k], c.seen![k])) && (
                  <Button className="self-start" onClick={() => setConfirm(c)}>Принять реквизиты суда</Button>
                )}
              </section>
            );
          })
        )}
        <DutyRatesPanel />
      </div>
      <Modal
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title="Принять реквизиты суда?"
        footer={<><Button variant="ghost" onClick={() => setConfirm(null)}>Отмена</Button><Button loading={busy} onClick={() => confirm && accept(confirm)}>Принять</Button></>}
      >
        <p className="text-text-2">Квитанция снова будет выдаваться — с реквизитами, прочитанными на сайте {confirm?.site}. Сверьте их с сайтом суда перед тем, как принять.</p>
      </Modal>
    </>
  );
}
