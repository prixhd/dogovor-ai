import { Sparkles } from "lucide-react";
import { AuroraBackground } from "@/components/ui/AuroraBackground";
import { LinkButton } from "@/components/ui/Button";
import { EditDemo } from "./EditDemo";

const points = [
  ["Подбирает документ по рассказу", "Опишите ситуацию своими словами: ИИ предложит шаблон и заполнит анкету по вашему рассказу."],
  ["Правки видны целиком", "Каждое изменение показано как было и как стало. Вы принимаете или отклоняете его отдельно."],
  ["Сверяет ссылки с нашей базой норм", "Ссылка на найденную статью помечается «есть в базе», остальные — «не подтверждено». Наличие статьи в базе не подтверждает правильность вывода ИИ или применимость нормы к вашей ситуации."],
] as const;

/**
 * The one dark block of the home page (08-mvp-plan, section 4; design review
 * 09.12): what the AI does and what stays with the person. It is one dark
 * panel with hard rounded edges (owner 09.12: a dark block keeps its walls; a
 * glow without walls belongs only on the light page). The ink aurora glows
 * strictly inside the panel: its overflow-hidden and rounded corners clip the
 * glow, so nothing leaks onto the page. A hairline ring keeps the panel edge
 * visible in the dark theme, where page and panel are almost the same colour.
 * The panel is dark in both themes, so its text uses on-ink tokens, not the
 * theme ones. The edit on the right is a small working demo (EditDemo) of how
 * a proposed change looks in the constructor.
 */
export function AiBlock() {
  return (
    <section aria-labelledby="ai-block-title" className="mx-auto max-w-[1240px] px-4 py-12 sm:px-6 sm:py-16">
      <div className="relative isolate overflow-hidden rounded-2xl bg-ink-block text-on-ink ring-1 ring-inset ring-on-ink/10 sm:rounded-3xl">
        <AuroraBackground tone="ink" className="inset-0" />
        <div className="grid items-center gap-12 px-6 py-14 sm:px-12 sm:py-20 lg:grid-cols-[1fr_1fr] lg:gap-16 lg:px-16">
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
      </div>
    </section>
  );
}
