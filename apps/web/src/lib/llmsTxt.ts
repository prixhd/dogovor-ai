// llms.txt (https://llmstxt.org): a plain summary of the site for AI search.
// The same pages as the sitemap, from the same switches, so it never names a
// page the site does not show. Facts only: no ratings, prices or promises.

type Input = {
  base: string;
  templates: { slug: string; title: string; description: string }[];
  support: boolean; // /lawyer and /court
  articles: boolean;
  contacts: boolean;
};

export function buildLlmsTxt({ base, templates, support, articles, contacts }: Input): string {
  const link = (path: string, title: string, about: string) => `- [${title}](${base}${path}): ${about}`;
  const pages = [
    link("/catalog", "Каталог документов", "шаблоны договоров и документов по российскому праву; анкета по шагам, скачивание в DOCX."),
    link("/ai", "Помощь с документом", "ИИ-помощник подбирает шаблон из каталога и помогает заполнить анкету."),
    link("/check", "Проверка документа", "загрузка готового договора для проверки рискованных условий."),
    link("/calculator", "Калькуляторы", "проценты по ст. 395 ГК РФ по ключевой ставке Банка России и госпошлина в суд."),
    link("/tariffs", "Тарифы", "что входит в бесплатный тариф и лимиты ИИ."),
    ...(support ? [link("/lawyer", "Юрист", "документы, которые составляет или проверяет юрист сервиса."), link("/court", "Документы в суд", "исковые заявления, отзывы и ходатайства готовит юрист.")] : []),
    ...(articles ? [link("/articles", "Статьи", "материалы о составлении и проверке договоров.")] : []),
    ...(contacts ? [link("/contacts", "Контакты", "как связаться с сервисом.")] : []),
  ];
  const lines = [
    "# договор.ai",
    "",
    "> Онлайн-конструктор юридических документов по российскому праву: анкета, заполнение по карточкам сторон и ИИ-помощник. Сервис помогает составить документ и не заменяет консультацию юриста.",
    "",
    "## Разделы",
    "",
    ...pages,
  ];
  if (templates.length) {
    lines.push("", "## Шаблоны", "", ...templates.map((t) => link(`/c/${t.slug}`, t.title, t.description || "шаблон документа.")));
  }
  return lines.join("\n") + "\n";
}
