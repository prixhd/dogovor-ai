import type { Template } from "@/lib/template";

/**
 * Server-rendered summary under the constructor: the template's own
 * description and the questionnaire's sections. The constructor draws the
 * document in the browser, so without this a crawler sees only the interface
 * (SEO review 08.12). Only data the template already has: nothing invented.
 */
export function TemplateAbout({ t }: { t: Pick<Template, "title" | "description" | "steps"> }) {
  return (
    <section aria-labelledby="template-about-title" className="border-t border-line bg-surface print:hidden">
      <div className="mx-auto flex max-w-[960px] flex-col gap-5 px-4 py-12 sm:px-6">
        <h2 id="template-about-title" className="font-display text-2xl font-bold">О документе: {t.title}</h2>
        {t.description && <p className="max-w-[70ch] text-text-2">{t.description}</p>}
        {t.steps.length > 0 && (
          <>
            <h3 className="font-display text-lg font-bold">Что заполняется в анкете</h3>
            <ol className="flex list-decimal flex-col gap-2 pl-5 text-text-2">
              {t.steps.map((s) => (
                <li key={s.id}>
                  <span className="font-medium text-text">{s.title}</span>
                  {s.hint && <>: {s.hint}</>}
                </li>
              ))}
            </ol>
          </>
        )}
        <p className="text-sm text-text-2">Лист документа собирается по ходу заполнения. Готовый документ можно скачать в формате .docx после входа.</p>
      </div>
    </section>
  );
}
