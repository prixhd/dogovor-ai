import { Norms } from "./Norms";
import { Tag } from "@/components/ui/Card";
import { Table, Td, Th } from "@/components/ui/Table";
import { severityLabel, type Finding, type Severity } from "@/lib/check";

const tone: Record<Severity, "coral" | "amber" | "gray"> = { high: "coral", medium: "amber", low: "gray" };

const quote = (s: string) => (s.length > 180 ? `${s.slice(0, 179)}…` : s);

/** «Таблица рисков»: a table on wide screens, cards on phones. */
export function RiskTable({ findings, blocks }: { findings: Finding[]; blocks: Record<string, string> }) {
  if (findings.length === 0) return <p className="rounded-2xl border border-line bg-surface px-5 py-8 text-text-2">ИИ не нашёл рискованных условий. Это не гарантия: для важных сделок покажите договор юристу.</p>;
  return (
    <>
      <div className="hidden md:block">
        <Table aria-label="Таблица рисков">
          <thead>
            <tr>
              <Th className="w-[26%]">Пункт договора</Th>
              <Th>Риск</Th>
              <Th className="w-28">Серьёзность</Th>
              <Th>Предложение</Th>
              <Th className="w-40">Норма</Th>
            </tr>
          </thead>
          <tbody>
            {findings.map((f, i) => (
              <tr key={i} className="align-top">
                <Td className="py-3 align-top text-caption text-text-2">{quote(blocks[f.block] ?? "")}</Td>
                <Td className="py-3 align-top text-sm">{f.risk}</Td>
                <Td className="py-3 align-top"><Tag tone={tone[f.severity]}>{severityLabel(f.severity)}</Tag></Td>
                <Td className="py-3 align-top text-sm">{f.suggestion}</Td>
                <Td className="py-3 align-top">{f.norm || f.citations?.length ? <div className="flex flex-wrap gap-1"><Norms f={f} /></div> : <span className="text-text-2">—</span>}</Td>
              </tr>
            ))}
          </tbody>
        </Table>
      </div>
      <ul className="flex flex-col gap-3 md:hidden" aria-label="Риски">
        {findings.map((f, i) => (
          <li key={i} className="flex flex-col gap-2 rounded-2xl border border-line bg-surface p-4">
            <div className="flex flex-wrap items-center gap-2"><Tag tone={tone[f.severity]}>{severityLabel(f.severity)}</Tag><Norms f={f} /></div>
            <p className="text-caption text-text-2">{quote(blocks[f.block] ?? "")}</p>
            <p className="text-sm font-medium">{f.risk}</p>
            <p className="text-sm">{f.suggestion}</p>
          </li>
        ))}
      </ul>
    </>
  );
}
