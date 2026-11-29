import { Table, Td, Th } from "@/components/ui/Table";
import { formatDate, formatRate, formatRub, type CalcResult } from "@/lib/calc";

/** Periods of the calculation: wide table, cards on phones. */
export function ResultTable({ r }: { r: CalcResult }) {
  return (
    <>
      <div className="hidden sm:block">
        <Table aria-label="Расчёт по периодам">
          <thead>
            <tr>
              <Th>Период</Th>
              <Th className="text-right">Дней</Th>
              <Th className="text-right">Ставка</Th>
              <Th className="text-right">Дней в году</Th>
              <Th className="text-right">Долг</Th>
              <Th className="text-right">Проценты</Th>
            </tr>
          </thead>
          <tbody>
            {r.periods.map((p) => (
              <tr key={p.from}>
                <Td className="whitespace-nowrap text-sm">{formatDate(p.from)} – {formatDate(p.to)}</Td>
                <Td className="text-right text-sm tabular-nums">{p.days}</Td>
                <Td className="text-right text-sm tabular-nums">{formatRate(p.rate)}</Td>
                <Td className="text-right text-sm tabular-nums">{p.yearDays}</Td>
                <Td className="whitespace-nowrap text-right text-sm tabular-nums">{formatRub(p.debt)}</Td>
                <Td className="whitespace-nowrap text-right text-sm font-medium tabular-nums">{formatRub(p.interest)}</Td>
              </tr>
            ))}
          </tbody>
        </Table>
      </div>
      <ul className="flex flex-col gap-2 sm:hidden" aria-label="Расчёт по периодам">
        {r.periods.map((p) => (
          <li key={p.from} className="rounded-2xl border border-line bg-surface p-3 text-sm">
            <p className="font-medium">{formatDate(p.from)} – {formatDate(p.to)}</p>
            <p className="text-text-2">{p.days} дн. · {formatRate(p.rate)} · {p.yearDays} дн. в году</p>
            <p className="mt-1 flex justify-between"><span className="text-text-2">Долг {formatRub(p.debt)}</span><span className="font-semibold">{formatRub(p.interest)}</span></p>
          </li>
        ))}
      </ul>
    </>
  );
}
