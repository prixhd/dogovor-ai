import type { Metadata } from "next";
import Link from "next/link";
import { ArrowRight, ClipboardList, IdCard, ListChecks, Lock, ShieldCheck, Sparkles, Download, EyeOff, Scale, ServerCog } from "lucide-react";
import { EntryStrip, HeroAsk } from "@/components/landing/EntryCards";
import { LiveSheet } from "@/components/landing/LiveSheet";
import { Guilloche } from "@/components/landing/Guilloche";
import { Topic } from "@/components/landing/Topic";
import { Faq } from "@/components/landing/Faq";
import { FeatureCard, FeatureGrid } from "@/components/ui/FeatureCard";
import { CrossDecor } from "@/components/ui/CrossDecor";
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
  ["На что опирается ИИ при правках и проверке?", "На нашу базу выдержек из ТК РФ, ГК РФ, НК РФ, ЖК РФ, закона о защите прав потребителей и закона о персональных данных (152-ФЗ). Ссылка на статью, которой нет в базе, помечается «не подтверждено»: мы не выдаём придуманные статьи."],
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
          <h1 className="animate-rise font-display text-4xl font-extrabold leading-[1.05] tracking-[-0.03em] sm:text-5xl lg:text-6xl">
            Конструктор юридических документов
          </h1>
          <p className="animate-rise text-lg leading-relaxed text-text-2 [animation-delay:80ms] max-w-2xl sm:text-xl">
            Объясните ИИ, какую задачу хотите решить. ИИ поможет выбрать шаблон и составит необходимый вам документ.
          </p>
        </div>
        <div className="-mt-5 max-w-[940px] animate-rise [animation-delay:160ms]"><HeroAsk count={templates.length} /></div>
        <EntryStrip />
      </section>

      {/* Popular */}
      <Topic id="popular" title="Популярные документы" kicker="От трудового договора до доверенности">
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {templates.length
            ? templates.slice(0, 6).map((t) => <TemplateCard key={t.slug} t={t} />)
            : Array.from({ length: 6 }, (_, i) => <Skeleton key={i} className="h-[220px] rounded-2xl" />)}
        </div>
        <Link href="/catalog" className="mt-8 inline-flex min-h-11 items-center gap-2 font-semibold text-accent-text underline-offset-4 hover:underline">
          Весь каталог<ArrowRight className="size-4" aria-hidden />
        </Link>
      </Topic>

      <Topic id="how" title="Как это работает" kicker="Три шага до готового файла" aurora="right">
        <div className="grid grid-cols-[minmax(0,1fr)] items-start gap-10 lg:grid-cols-[minmax(0,1fr)_minmax(0,1fr)] lg:gap-14">
        <FeatureGrid as="ol">
          {[
            { icon: <ClipboardList />, title: "Ответьте на вопросы", text: "Анкета по шагам: только то, что нужно для вашего документа. Лист справа обновляется на лету." },
            { icon: <IdCard />, title: "Подставьте реквизиты", text: "Выберите сохранённую карточку компании или человека, или вставьте реквизиты текстом: ИИ разложит их по полям." },
            { icon: <Download />, title: "Скачайте документ", text: "Проверьте текст, при желании доработайте с ИИ и скачайте .docx. Документ сохранится в кабинете." },
          ].map(({ icon, title, text }, i) => (
            <FeatureCard key={title} as="li" icon={icon} title={title} mark={`0${i + 1}`}>{text}</FeatureCard>
          ))}
        </FeatureGrid>
          <LiveSheet />
        </div>
        <FeatureGrid className="mt-8 md:grid-cols-3">
          {[
            { icon: <ListChecks />, title: "Конструктор", text: "Классическая анкета без ИИ: работает всегда и для всех." },
            { icon: <IdCard />, title: "По карточке", text: "Реквизиты сторон из профиля в один клик." },
            { icon: <Sparkles />, title: "С ИИ", text: "Подбор документа по вашему описанию и правки в пользу нужной стороны." },
          ].map(({ icon, title, text }) => (
            <FeatureCard key={title} icon={icon} title={title}>{text}</FeatureCard>
          ))}
        </FeatureGrid>
      </Topic>

      <Topic id="security" title="Безопасность" kicker="Ваши данные остаются вашими">
        <FeatureGrid className="sm:grid-cols-2 lg:grid-cols-4">
          {[
            { icon: <Lock />, title: "Шифрованные пароли", text: "Пароли хранятся только как хеш argon2id, сессии в защищённых cookie." },
            { icon: <EyeOff />, title: "Минимум данных в ИИ", text: "Паспортные данные и лишние персональные сведения не уходят в модель." },
            { icon: <ShieldCheck />, title: "Доступ только у вас", text: "Каждый запрос проверяет владельца документа или карточки." },
            { icon: <ServerCog />, title: "Лимиты и защита", text: "Ограничение частоты входа и ИИ-запросов, защита от подмены запросов." },
          ].map(({ icon, title, text }) => (
            <FeatureCard key={title} icon={icon} title={title}>{text}</FeatureCard>
          ))}
        </FeatureGrid>
        <div className="mt-6 flex items-start gap-4 rounded-3xl border border-tag-amber-fg/25 bg-tag-amber/50 p-6">
          <Scale className="mt-0.5 size-6 shrink-0 text-tag-amber-fg" />
          <p className="text-ui leading-relaxed">
            <b>Сервис не заменяет юриста.</b> Документы составлены по тексту законов и типовой практике. Для важных сделок покажите готовый документ специалисту.
          </p>
        </div>
      </Topic>

      <Topic id="faq" title="Вопросы и ответы" kicker="Коротко о главном" aurora="left">
        <Faq items={faq} />
        <div className="relative mt-20">
          <CrossDecor at="top-start" />
          <CrossDecor at="bottom-end" />
          <div data-testid="final-cta" className="relative isolate flex flex-col items-center gap-6 overflow-hidden rounded-3xl bg-accent px-6 py-16 text-center text-white dark:text-accent-ink">
            {/* The rosette of the first screen at both sides, pale, in the text colour
                (owner, 05.12); gone below 768 px, where the two would overlap (owner, 09.12). */}
            <span data-testid="cta-rosette" aria-hidden className="pointer-events-none absolute -right-14 hidden md:block -top-[72px] -z-10 w-[380px] opacity-[0.13]"><Guilloche className="w-full" /></span>
            <span data-testid="cta-rosette" aria-hidden className="pointer-events-none absolute -bottom-20 hidden md:block -left-14 -z-10 w-[380px] opacity-[0.13]"><Guilloche className="w-full" /></span>
            <Sparkles className="size-8" />
            <h2 className="max-w-2xl font-display text-3xl font-extrabold tracking-tight sm:text-5xl">Соберите первый документ прямо сейчас</h2>
            <Link href="/catalog" className="inline-flex h-14 items-center gap-2 rounded-full bg-surface px-8 font-medium text-text transition-colors hover:bg-surface-2">
              Выбрать документ
            </Link>
          </div>
        </div>
      </Topic>
    </>
  );
}
