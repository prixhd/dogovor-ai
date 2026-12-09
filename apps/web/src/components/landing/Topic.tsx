import type { ReactNode } from "react";
import { AuroraBackground } from "@/components/ui/AuroraBackground";

type TopicProps = { id: string; title: string; kicker: string; children: ReactNode;
  /** A slow aurora behind the section, glowing from this top corner (one or two sections per page). */
  aurora?: "right" | "left";
};

/**
 * A landing section whose header pins under the site header while the
 * section is on screen; the next Topic's header pushes it out (each header is
 * sticky only inside its own section).
 */
export function Topic({ id, title, kicker, children, aurora }: TopicProps) {
  return (
    <section id={id} aria-labelledby={`${id}-title`} className={aurora ? "topic isolate" : "topic"}>
      {aurora && <AuroraBackground corner={aurora} />}
      <div className="topic-head border-b border-line/70 bg-bg/85">
        <div className="topic-head-inner mx-auto flex max-w-[1240px] origin-left items-baseline gap-4 px-4 py-5 sm:gap-6 sm:px-6">
          <h2 id={`${id}-title`} className="font-display text-2xl font-extrabold tracking-tight sm:text-4xl">{title}</h2>
          <span className="ml-auto hidden text-sm text-text-2 md:block">{kicker}</span>
        </div>
      </div>
      <div className="mx-auto max-w-[1240px] px-4 pb-28 pt-12 sm:px-6 sm:pb-36 sm:pt-16">{children}</div>
    </section>
  );
}
