import { Sparkles } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";

const points = [
  ["Подбирает документ по рассказу", "Опишите ситуацию своими словами: ИИ предложит шаблон и заполнит анкету по вашему рассказу."],
  ["Правки видны целиком", "Каждое изменение показано как было и как стало. Вы принимаете или отклоняете его отдельно."],
  ["Ссылается только на нормы из базы", "Статьи берутся из нашей базы выдержек законов. Ссылку, которой там нет, ИИ помечает «не подтверждено»."],
] as const;

/**
 * The one dark block of the home page (08-mvp-plan, section 4; design review
 * 09.12): what the AI does and what stays with the person. It sits on
 * ink-block, dark in both themes, so its text uses on-ink, not the theme
 * tokens. The edit on the right is a static example of how a proposed change
 * looks in the constructor.
 */
export function AiBlock() {
  return (
    <section aria-labelledby="ai-block-title" className="border-y border-line bg-ink-block text-on-ink">
      <div className="mx-auto grid max-w-[1240px] items-center gap-12 px-4 py-20 sm:px-6 sm:py-28 lg:grid-cols-[1fr_1fr] lg:gap-16">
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

        <figure aria-label="Пример правки ИИ: было и стало" className="rounded-3xl border border-on-ink/15 bg-on-ink/[0.04] p-6 sm:p-8">
          <figcaption className="text-caption text-on-ink/60">Правка к пункту 1.2 трудового договора</figcaption>
          <p className="mt-5 font-serif text-lg leading-relaxed">
            Работнику устанавливается испытание сроком{" "}
            <del className="text-on-ink/45 decoration-on-ink/45">6 месяцев</del>{" "}
            <ins className="rounded box-decoration-clone bg-ai/25 px-1 no-underline">3 месяца</ins>{" "}
            (ст. 70 ТК РФ).
          </p>
          <p className="mt-5 border-t border-on-ink/15 pt-5 text-caption leading-relaxed text-on-ink/70">
            Испытание не может быть дольше трёх месяцев. Шесть допустимы только для руководителей, главных бухгалтеров, их заместителей и руководителей филиалов (ст. 70 ТК РФ).
          </p>
          <div aria-hidden="true" className="mt-6 flex gap-2 text-caption font-medium">
            <span className="rounded-full bg-on-ink px-4 py-2 text-ink-block">Принять</span>
            <span className="rounded-full border border-on-ink/25 px-4 py-2">Отклонить</span>
          </div>
        </figure>
      </div>
    </section>
  );
}
