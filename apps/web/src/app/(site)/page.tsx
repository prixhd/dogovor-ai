import type { Metadata } from "next";
import Link from "next/link";
import { ClipboardList, IdCard, ListChecks, Lock, ShieldCheck, Sparkles, Download, EyeOff, Scale, ServerCog } from "lucide-react";
import { EntryStrip, HeroAsk } from "@/components/landing/EntryCards";
import { LiveSheet } from "@/components/landing/LiveSheet";
import { Guilloche } from "@/components/landing/Guilloche";
import { Topic } from "@/components/landing/Topic";
import { Faq } from "@/components/landing/Faq";
import { FeatureCard, FeatureGrid } from "@/components/ui/FeatureCard";
import { TemplateCard } from "@/components/catalog/TemplateCard";
import { Skeleton } from "@/components/ui/Card";
import { fetchCatalog } from "@/lib/catalog";
import { jsonLdHtml, siteJsonLd, siteUrl } from "@/lib/seo";

// Cached for everyone and regenerated every 60 s (public CSP, lib/csp.ts).
export const revalidate = 60;

// Title and description come from the root layout; the home page adds its own address.
export const metadata: Metadata = { alternates: { canonical: "/" } };

const faq = [
  ["Это бесплатно?", "Да. Анкета, предпросмотр, скачивание DOCX и ИИ-помощник с дневным лимитом вопросов бесплатны. Для скачивания и сохранения нужен вход: так документы и карточки сторон остаются в вашем профиле."],
  ["Можно ли использовать документ без юриста?", "Шаблоны составлены по тексту законов и типовой практике. Сервис помогает составить документ, но не заменяет консультацию: для важных сделок покажите документ юристу."],
  ["На что опирается ИИ при правках и проверке?", "На нашу базу выдержек из ТК РФ, ГК РФ, НК РФ и закона о персональных данных (152-ФЗ). Ссылка на статью, которой нет в базе, помечается «не подтверждено»: мы не выдаём придуманные статьи."],
  ["ИИ сам меняет мой договор?", "Нет. ИИ только предлагает правки. Каждую вы видите как подсвеченную разницу и принимаете или отклоняете отдельно."],
  ["Что такое карточки сторон?", "Сохранённые реквизиты: ваша компания, ИП или физлицо. Выберите карточку для роли «Работодатель» или «Арендатор», и поля заполнятся сами."],
  ["Где хранятся мои данные?", "В базе сервиса, доступ только у вас. Паспортные данные не отправляются в ИИ, а документы и карточки можно удалить в любой момент."],
] as const;

export default async function Home() {
  const templates = await fetchCatalog();
  return (
    <>
      <script type="application/ld+json" dangerouslySetInnerHTML={{ __html: jsonLdHtml(siteJsonLd(siteUrl())) }} />
      {/* First screen: what the service is, its distinctive action (tell the
          story, get the right document), and the three ways in. */}
      <section className="relative isolate mx-auto flex max-w-[1240px] flex-col gap-10 px-4 pb-20 pt-10 sm:px-6 lg:pb-24 lg:pt-16">
        {/* The one decorative element: a faint guilloché, as on official papers. */}
        <Guilloche className="pointer-events-none absolute right-2 top-6 -z-10 hidden w-[440px] text-accent opacity-[0.14] lg:block dark:opacity-[0.11]" />
        <div className="flex max-w-3xl flex-col gap-5">
          <h1 className="font-display text-4xl font-extrabold leading-[1.05] tracking-[-0.03em] sm:text-5xl lg:text-6xl">
            Конструктор юридических документов
          </h1>
          <p className="max-w-2xl text-lg leading-relaxed text-text-2 sm:text-xl">
            Объясните ИИ, какую задачу хотите решить. ИИ поможет выбрать шаблон и составит необходимый вам документ.
          </p>
        </div>
        <div className="-mt-5 max-w-[940px]"><HeroAsk count={templates.length} /></div>
        <EntryStrip />
      </section>

      {/* Popular */}
      <section aria-labelledby="popular-title" className="mx-auto max-w-[1240px] px-4 pb-28 sm:px-6">
        <div className="mb-8 flex items-end justify-between gap-4">
          <div>
            <h2 id="popular-title" className="font-display text-3xl font-extrabold tracking-tight sm:text-4xl">Популярные документы</h2>
            <p className="mt-2 text-text-2">Самое нужное: от трудового договора до доверенности.</p>
          </div>
          <Link href="/catalog" className="hidden font-medium text-accent-text hover:underline sm:block">Весь каталог</Link>
        </div>
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {templates.length
            ? templates.slice(0, 6).map((t) => <TemplateCard key={t.slug} t={t} />)
            : Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-[220px] rounded-2xl" />)}
        </div>
      </section>

      <Topic id="how" title="Как это работает" kicker="Три шага до готового файла">
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:gap-14">
        <FeatureGrid as="ol">
          {[
            [<ClipboardList key="i" />, "Ответьте на вопросы", "Анкета по шагам: только то, что нужно для вашего документа. Лист справа обновляется на лету."],
            [<IdCard key="i" />, "Подставьте реквизиты", "Выберите сохранённую карточку компании или человека, или вставьте реквизиты текстом: ИИ разложит их по полям."],
            [<Download key="i" />, "Скачайте документ", "Проверьте текст, при желании доработайте с ИИ и скачайте .docx. Документ сохранится в кабинете."],
          ].map(([icon, title, text], i) => (
            <FeatureCard key={i} as="li" icon={icon} title={title as string} mark={`0${i + 1}`}>{text}</FeatureCard>
          ))}
        </FeatureGrid>
          <LiveSheet />
        </div>
        <FeatureGrid className="mt-8 md:grid-cols-3">
          {[
            [<ListChecks key="i" />, "Конструктор", "Классическая анкета без ИИ: работает всегда и для всех."],
            [<IdCard key="i" />, "По карточке", "Реквизиты сторон из профиля в один клик."],
            [<Sparkles key="i" />, "С ИИ", "Подбор документа по вашему описанию и правки в пользу нужной стороны."],
          ].map(([icon, t, d]) => (
            <FeatureCard key={t as string} icon={icon} title={t as string}>{d}</FeatureCard>
          ))}
        </FeatureGrid>
      </Topic>

      <Topic id="security" title="Безопасность" kicker="Ваши данные остаются вашими">
        <FeatureGrid className="sm:grid-cols-2 lg:grid-cols-4">
          {[
            [<Lock key="i" />, "Шифрованные пароли", "Пароли хранятся только как хеш argon2id, сессии в защищённых cookie."],
            [<EyeOff key="i" />, "Минимум данных в ИИ", "Паспортные данные и лишние персональные сведения не уходят в модель."],
            [<ShieldCheck key="i" />, "Доступ только у вас", "Каждый запрос проверяет владельца документа или карточки."],
            [<ServerCog key="i" />, "Лимиты и защита", "Ограничение частоты входа и ИИ-запросов, защита от подмены запросов."],
          ].map(([icon, t, d]) => (
            <FeatureCard key={t as string} icon={icon} title={t as string}>{d}</FeatureCard>
          ))}
        </FeatureGrid>
        <div className="mt-6 flex items-start gap-4 rounded-3xl border border-tag-amber-fg/25 bg-tag-amber/50 p-6">
          <Scale className="mt-0.5 size-6 shrink-0 text-tag-amber-fg" />
          <p className="text-ui leading-relaxed">
            <b>Сервис не заменяет юриста.</b> Документы составлены по тексту законов и типовой практике. Для важных сделок покажите готовый документ специалисту.
          </p>
        </div>
      </Topic>

      <Topic id="faq" title="Вопросы и ответы" kicker="Коротко о главном">
        <Faq items={faq} />
        <div data-testid="final-cta" className="relative isolate mt-20 flex flex-col items-center gap-6 overflow-hidden rounded-[32px] bg-accent px-6 py-16 text-center text-white dark:text-accent-ink">
          {/* The rosette of the first screen at both sides, pale, in the text colour (owner, 05.12). */}
          <span data-testid="cta-rosette" aria-hidden className="pointer-events-none absolute -right-14 -top-[72px] -z-10 w-[380px] opacity-[0.13]"><Guilloche className="w-full" /></span>
          <span data-testid="cta-rosette" aria-hidden className="pointer-events-none absolute -bottom-20 -left-14 -z-10 w-[380px] opacity-[0.13]"><Guilloche className="w-full" /></span>
          <Sparkles className="size-8" />
          <h2 className="max-w-2xl font-display text-3xl font-extrabold tracking-tight sm:text-5xl">Соберите первый документ прямо сейчас</h2>
          <Link href="/catalog" className="inline-flex h-14 items-center gap-2 rounded-full bg-white px-8 font-medium text-[#14151a] transition-colors hover:bg-[#f1f1f3] dark:bg-[#14151a] dark:text-white dark:hover:bg-[#2c2e36]">
            Выбрать документ
          </Link>
        </div>
      </Topic>
    </>
  );
}
