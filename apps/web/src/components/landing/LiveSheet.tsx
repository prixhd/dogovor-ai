"use client";

import Link from "next/link";
import { useState } from "react";
import { heroDefaults, probationOptions, probationText, shown, type HeroValues } from "@/lib/heroSheet";

// An editable field set inside the contract text, sized to its content.
const field =
  "max-w-full min-w-0 rounded bg-[#fde3df] px-1 [font:inherit] text-inherit outline-none [field-sizing:content] focus:bg-[#fbd0ca] focus:ring-2 focus:ring-[#b8392f]";

/**
 * The home page's live sheet: a piece of an employment contract whose
 * highlighted fields can be edited in place; clause text follows at once,
 * the way the constructor works.
 */
export function LiveSheet() {
  const [v, setV] = useState<HeroValues>(heroDefaults);
  const set = (k: keyof HeroValues) => (e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>) =>
    setV((cur) => ({ ...cur, [k]: k === "probation" ? Number(e.target.value) : e.target.value }));
  const input = (k: "employer" | "employee" | "position" | "salary", label: string) => (
    <input
      aria-label={label}
      value={v[k]}
      onChange={set(k)}
      size={Math.max(v[k].length, 8)}
      maxLength={60}
      className={field}
    />
  );

  return (
    <figure data-testid="live-sheet" className="flex flex-col gap-4">
      <div className="doc-sheet rounded-lg border border-line px-5 py-8 [color-scheme:light] [overflow-wrap:anywhere] text-[14px] leading-[1.75] shadow-lift sm:px-10 sm:py-10 sm:text-[15px]">
        <p className="text-center font-bold tracking-wide">ТРУДОВОЙ ДОГОВОР</p>
        <div className="mt-2 flex justify-between text-[13px] text-[#555]">
          <span>г. Москва</span>
          <span>«___» __________ 20__ г.</span>
        </div>
        <p className="mt-5">
          {input("employer", "Работодатель")}, именуемое(-ый) в дальнейшем «Работодатель», и {input("employee", "Работник")},
          именуемый(-ая) в дальнейшем «Работник», заключили настоящий договор о нижеследующем.
        </p>
        <p className="mt-4 text-center font-bold">1. Предмет договора</p>
        <p className="mt-2">
          1.1. Работник принимается на работу в {shown(v.employer)} на должность {input("position", "Должность")}.
        </p>
        <p className="mt-2">
          1.2.{" "}
          <span aria-live="polite">{probationText(v.probation)}</span>{" "}
          <label className="whitespace-nowrap text-[13px] text-[#555]">
            Срок:{" "}
            <select aria-label="Срок испытания" value={v.probation} onChange={set("probation")} className={`${field} cursor-pointer`}>
              {probationOptions.map((m) => (
                <option key={m} value={m}>{m === 0 ? "без испытания" : `${m} мес.`}</option>
              ))}
            </select>
          </label>
        </p>
        <p className="mt-2">1.3. Договор заключён на неопределённый срок.</p>
        <p className="mt-4 text-center font-bold">2. Оплата труда</p>
        <p className="mt-2">2.1. Работнику устанавливается должностной оклад {input("salary", "Оклад, рублей")} рублей в месяц.</p>
        <div aria-hidden className="mt-4 space-y-2">
          <div className="h-2 w-full rounded bg-[#eee]" />
          <div className="h-2 w-11/12 rounded bg-[#eee]" />
        </div>
      </div>
      <figcaption className="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1 px-1 text-sm text-text-2">
        <span>Поправьте подсвеченное: так работает конструктор.</span>
        <Link href="/c/trudovoy-dogovor" className="font-medium text-accent-text hover:underline">Открыть трудовой договор</Link>
      </figcaption>
    </figure>
  );
}
