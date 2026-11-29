import type { ReactNode } from "react";

type TopicProps = { id: string; num: string; title: string; kicker: string; children: ReactNode };

/**
 * A landing section whose header pins under the site header while the
 * section is on screen; the next Topic's header pushes it out (each header is
 * sticky only inside its own section).
 */
export function Topic({ id, num, title, kicker, children }: TopicProps) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className="topic">
      <div className="topic-head border-b border-line/70 bg-bg/85">
        <div className="topic-head-inner mx-auto flex max-w-[1240px] origin-left items-baseline gap-4 px-4 py-5 sm:gap-6 sm:px-6">
          <span className="font-display text-sm font-bold tabular-nums text-accent">{num}</span>
          <h2 id={`${id}-title`} className="font-display text-2xl font-extrabold tracking-tight sm:text-[34px]">{title}</h2>
          <span className="ml-auto hidden text-sm text-text-2 md:block">{kicker}</span>
        </div>
      </div>
      <div className="mx-auto max-w-[1240px] px-4 pb-28 pt-12 sm:px-6 sm:pb-36 sm:pt-16">{children}</div>
    </section>
  );
}
