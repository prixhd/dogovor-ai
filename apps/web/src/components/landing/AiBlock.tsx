import { Sparkles } from "lucide-react";
import { AuroraBackground } from "@/components/ui/AuroraBackground";
import { LinkButton } from "@/components/ui/Button";
import { EditDemo } from "./EditDemo";

const points = [
  ["Подбирает документ по рассказу", "Опишите ситуацию своими словами: ИИ предложит шаблон и заполнит анкету по вашему рассказу."],
  ["Правки видны целиком", "Каждое изменение показано как было и как стало. Вы принимаете или отклоняете его отдельно."],
  ["Ссылается только на нормы из базы", "Статьи берутся из нашей базы выдержек законов. Ссылку, которой там нет, ИИ помечает «не подтверждено»."],
] as const;

/**
 * The one dark block of the home page (08-mvp-plan, section 4; design review
 * 09.12): what the AI does and what stays with the person. It sits on
 * ink-block, dark in both themes, so its text uses on-ink, not the theme
 * tokens. It has no hard walls: the background fades in from the page over
 * the first 128px and out over the last 128px (the padding keeps all text on
 * the solid part), and the ink aurora glows behind it. The edit on the right
 * is a small working demo (EditDemo) of how a proposed change looks in the
 * constructor.
 */
export function AiBlock() {
  return (
    <section
      aria-labelledby="ai-block-title"
      className="relative isolate bg-[linear-gradient(to_bottom,transparent,var(--ink-block)_128px,var(--ink-block)_calc(100%-128px),transparent)] text-on-ink"
    >
      <AuroraBackground tone="ink" className="inset-0" />
      <div className="mx-auto grid max-w-[1240px] items-center gap-12 px-4 py-32 sm:px-6 sm:py-40 lg:grid-cols-[1fr_1fr] lg:gap-16">
        <div className="flex flex-col gap-8">
          <h2 id="ai-block-title" className="max-w-xl font-display text-3xl font-extrabold tracking-tight sm:text-5xl">
            ИИ предлагает, решаете вы
          </h2>
          <dl className="flex max-w-xl flex-col gap-6">
            {points.map(([title, text]) => (
              <div key={title} className="border-t border-on-ink/15 pt-5">
                <dt className="font-display text-lg font-bold">{title}</dt>
                <dd className="mt-1.5 leading-relaxed text-on-ink/70">{text}</dd>
              </div>
            ))}
          </dl>
          <LinkButton href="/ai" variant="ai" className="self-start">
            <Sparkles className="size-4" aria-hidden />Спросить ИИ
          </LinkButton>
        </div>

        <EditDemo />
      </div>
    </section>
  );
}
