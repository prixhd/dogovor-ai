"use client";

import { memo, useEffect, useRef, useState } from "react";
import type { RenderedBlock, RenderedDoc, Segment } from "@/lib/template";
import { cn } from "@/lib/cn";
import { Skeleton } from "@/components/ui/Card";
import { ClauseHint } from "./ClauseHint";

type Props = {
  doc: RenderedDoc | null;
  activeField?: string;
  onFieldClick?: (id: string) => void;
  /** Block ids to highlight (e.g. AI suggestions under review). */
  highlight?: Record<string, "add" | "change" | "remove">;
  renderExtra?: (b: RenderedBlock) => React.ReactNode;
};

/** The white A4-like "sheet" with live document text. */
/** Screen-reader label for the "?" button: the clause number, or the first words of an unnumbered block. */
function hintLabel(b: RenderedBlock): string {
  if (b.num) return `Пояснение к пункту ${b.num.replace(/\.$/, "")}`;
  const words = (b.segments ?? []).map((s) => s.t).join("").trim().split(/\s+/).slice(0, 5).join(" ");
  return words ? `Пояснение к абзацу «${words}…»` : "Пояснение к абзацу";
}

/** A field value in the sheet; it flashes softly when the value changes
 *  (not on the first render, so opening a document stays calm). */
function FieldValue({ text, missing }: { text: string; missing: boolean }) {
  const prev = useRef(text);
  const [flash, setFlash] = useState(0);
  useEffect(() => {
    if (prev.current !== text && !missing) setFlash((n) => n + 1);
    prev.current = text;
  }, [text, missing]);
  return <span key={flash} className={flash ? "field-flash" : undefined}>{text}</span>;
}

/** Memoized: typing in the form re-renders the constructor, but the sheet
 *  changes only when the preview answers (review 08.12). */
export const DocSheet = memo(function DocSheet({ doc, activeField, onFieldClick, highlight, renderExtra }: Props) {
  if (!doc) {
    return (
      <div className="doc-sheet mx-auto flex w-full max-w-[760px] flex-col gap-3 rounded-lg p-10 shadow-lift">
        <Skeleton className="mx-auto h-5 w-1/2 !bg-[#eee]" />
        {Array.from({ length: 10 }, (_, i) => <Skeleton key={i} className={cn("h-3 !bg-[#eee]", i % 3 === 2 ? "w-2/3" : "w-full")} />)}
      </div>
    );
  }
  const seg = (s: Segment, i: number) => {
    if (!s.f) return <span key={i}>{s.t}</span>;
    return (
      <button
        type="button"
        key={i}
        onClick={() => onFieldClick?.(s.f!)}
        title={s.m ? "Не заполнено: нажмите, чтобы перейти к полю" : "Перейти к полю"}
        className={cn(
          "rounded-[3px] px-0.5 text-left transition-colors [font:inherit]",
          s.m ? "bg-[#fff3d6] text-[#a07400]" : "bg-[#fde3df]/70 hover:bg-[#fde3df]",
          activeField === s.f && "ring-2 ring-[#ef5b50]/50",
        )}
      >
        <FieldValue text={s.t} missing={!!s.m} />
      </button>
    );
  };
  return (
    <article aria-label="Предпросмотр документа" className="doc-sheet mx-auto w-full max-w-[760px] rounded-lg px-6 py-10 text-[14.5px] leading-[1.65] shadow-lift sm:px-14 sm:py-14">
      {doc.blocks.map((b) => {
        const hl = highlight?.[b.id];
        const hint = b.hint ? <ClauseHint text={b.hint} label={hintLabel(b)} /> : null;
        const cls = cn(
          "relative rounded transition-colors",
          hl === "add" && "bg-[#dcf3e9] outline outline-2 outline-[#2fa67a]/40",
          hl === "change" && "bg-[#e8ecff] outline outline-2 outline-[#4f6bff]/40",
          hl === "remove" && "bg-[#fde3df] line-through opacity-70",
          (b.edited || b.inserted) && !hl && "border-l-2 border-[#4f6bff]/60 pl-2",
        );
        let el: React.ReactNode;
        switch (b.style) {
          case "title":
            el = <h2 className="text-center text-[17px] font-bold tracking-wide">{b.segments?.map(seg)}</h2>;
            break;
          case "subtitle":
            el = <p className="mb-6 flex justify-between gap-4 whitespace-pre-wrap text-[13.5px]">{b.segments?.map(seg)}</p>;
            break;
          case "heading":
            el = <h3 className="mt-6 text-center font-bold">{b.num} {b.segments?.map(seg)}{hint}</h3>;
            break;
          case "right":
            el = <p className="whitespace-pre-wrap text-right">{b.segments?.map(seg)}{hint}</p>;
            break;
          case "cols":
            el = (
              <div className="mt-2 grid gap-6 text-[13px] sm:grid-cols-2">
                {b.cols?.map((c, i) => <p key={i} className="whitespace-pre-wrap">{c.map(seg)}</p>)}
              </div>
            );
            break;
          default:
            el = <p className="text-justify">{b.num && <span className="mr-1">{b.num}</span>}{b.segments?.map(seg)}{hint}</p>;
        }
        return (
          <div key={b.id} id={`blk-${b.id}`} data-block={b.id} className={cn("mb-2.5", cls)}>
            {el}
            {renderExtra?.(b)}
          </div>
        );
      })}
    </article>
  );
});
