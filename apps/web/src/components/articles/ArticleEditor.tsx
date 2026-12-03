"use client";

import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { ExternalLink, ImagePlus, Trash2, X } from "lucide-react";
import { MarkdownToolbar, uploadImage } from "./MarkdownToolbar";
import { AdminPageHead } from "@/components/admin/AdminPageHead";
import { Button } from "@/components/ui/Button";
import { Skeleton, Tag } from "@/components/ui/Card";
import { Modal } from "@/components/ui/Modal";
import { useToast } from "@/components/ui/Toast";
import { api, ApiError } from "@/lib/api";
import { slugify } from "@/lib/articles";
import { cn } from "@/lib/cn";
import { Glider } from "@/components/ui/Glider";

type Article = { id: string; slug: string; title: string; body: string; cover: string; seoTitle: string; seoDescription: string; tags: string[]; templates: string[]; status: "draft" | "published" };
type Tpl = { slug: string; title: string };

const field = "h-11 w-full rounded-xl border border-line bg-bg px-3 outline-none focus:border-ai focus:ring-4 focus:ring-ai/15";

/** Article editor: fields, Markdown with a toolbar and a server preview. */
export function ArticleEditor({ id }: { id: string }) {
  const router = useRouter();
  const toast = useToast();
  const [a, setA] = useState<Article | null>(null);
  const [tags, setTags] = useState("");
  const [templates, setTemplates] = useState<Tpl[]>([]);
  const [tab, setTab] = useState<"text" | "preview">("text");
  const [preview, setPreview] = useState("");
  const [busy, setBusy] = useState("");
  const [dirty, setDirty] = useState(false);
  const [confirm, setConfirm] = useState(false);
  const [failed, setFailed] = useState(false);
  // The address the article is published under (the field may hold an unsaved one).
  const [savedSlug, setSavedSlug] = useState("");
  const previewSeq = useRef(0);
  const body = useRef<HTMLTextAreaElement>(null);
  const cover = useRef<HTMLInputElement>(null);

  // Load once per article. A response from a superseded run (React runs
  // effects twice in development) must not overwrite what the editor typed.
  const toastRef = useRef(toast);
  toastRef.current = toast;
  useEffect(() => {
    let cancelled = false;
    api<{ article: Article }>(`/admin/articles/${id}`)
      .then(({ article }) => {
        if (cancelled) return;
        setA(article);
        setSavedSlug(article.slug);
        setTags(article.tags.join(", "));
      })
      .catch(() => !cancelled && setFailed(true));
    api<{ templates: Tpl[] }>("/templates").then((r) => !cancelled && setTemplates(r.templates)).catch(() => {});
    return () => {
      cancelled = true;
    };
  }, [id]);

  // Preview of the current text; a late response never overwrites a newer one.
  const bodyText = a?.body;
  useEffect(() => {
    if (tab !== "preview" || bodyText === undefined) return;
    const seq = ++previewSeq.current;
    api<{ html: string }>("/admin/articles/preview", { method: "POST", json: { body: bodyText } })
      .then((r) => seq === previewSeq.current && setPreview(r.html))
      .catch(() => seq === previewSeq.current && setPreview("<p>Предпросмотр не загрузился</p>"));
  }, [tab, bodyText]);

  // Warn before leaving with unsaved changes.
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener("beforeunload", warn);
    return () => window.removeEventListener("beforeunload", warn);
  }, [dirty]);

  if (failed) return <div className="p-8 text-text-2" role="alert">Статья не загрузилась. <Link href="/admin/articles" className="text-ai-strong underline">К списку статей</Link></div>;
  if (!a) return <div className="p-8"><Skeleton className="h-96" /></div>;
  // Functional update: an async upload must not revert edits made meanwhile.
  const set = (patch: Partial<Article>) => {
    setA((cur) => (cur ? { ...cur, ...patch } : cur));
    setDirty(true);
  };

  const save = async (): Promise<boolean> => {
    setBusy("save");
    try {
      // Only the editable fields: the API refuses unknown ones.
      const fields = { title: a.title, slug: a.slug, body: a.body, cover: a.cover, seoTitle: a.seoTitle, seoDescription: a.seoDescription, templates: a.templates, tags: tags.split(",").map((t) => t.trim()).filter(Boolean) };
      const r = await api<{ article: Article }>(`/admin/articles/${id}`, { method: "PUT", json: fields });
      setA(r.article);
      setSavedSlug(r.article.slug);
      setTags(r.article.tags.join(", "));
      setDirty(false);
      toast("Сохранено", "success");
      return true;
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось сохранить", "error");
      return false;
    } finally {
      setBusy("");
    }
  };
  const status = async (to: "publish" | "unpublish") => {
    if (to === "publish" && !(await save())) return;
    setBusy(to);
    try {
      const r = await api<{ article: Article }>(`/admin/articles/${id}/${to}`, { method: "POST" });
      setA((cur) => (cur ? { ...cur, status: r.article.status } : cur));
      toast(to === "publish" ? "Статья опубликована" : "Статья снята с публикации", "success");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось", "error");
    } finally {
      setBusy("");
    }
  };
  const remove = async () => {
    setBusy("delete");
    try {
      await api(`/admin/articles/${id}`, { method: "DELETE" });
      setDirty(false);
      router.push("/admin/articles");
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось удалить", "error");
      setBusy("");
    }
  };
  const setCover = async (f: File | undefined) => {
    if (!f) return;
    try {
      set({ cover: await uploadImage(f) });
    } catch (e) {
      toast(e instanceof ApiError ? e.message : "Не удалось загрузить картинку", "error");
    } finally {
      if (cover.current) cover.current.value = "";
    }
  };

  return (
    <>
      <AdminPageHead
        title={a.title || "Статья"}
        crumb="Статьи"
        actions={
          <>
            <Tag tone={a.status === "published" ? "green" : "gray"}>{a.status === "published" ? "Опубликована" : "Черновик"}</Tag>
            {a.status === "published" && <Link href={`/articles/${savedSlug}`} target="_blank" className="flex items-center gap-1 text-sm text-ai-strong hover:underline"><ExternalLink className="size-4" />На сайте</Link>}
            <Button size="sm" variant="secondary" onClick={save} loading={busy === "save"}>Сохранить{dirty ? " *" : ""}</Button>
            {a.status === "published" ? (
              <Button size="sm" variant="secondary" onClick={() => status("unpublish")} loading={busy === "unpublish"}>Снять с публикации</Button>
            ) : (
              <Button size="sm" onClick={() => status("publish")} loading={busy === "publish"}>Опубликовать</Button>
            )}
            <Button size="sm" variant="ghost" onClick={() => setConfirm(true)} aria-label="Удалить статью"><Trash2 className="size-4" /></Button>
          </>
        }
      />
      <div className="grid gap-6 p-5 sm:p-8 xl:grid-cols-[minmax(0,1fr)_340px]">
        <div className="flex min-w-0 flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">Заголовок<input value={a.title} onChange={(e) => set({ title: e.target.value })} maxLength={200} className={cn(field, "font-normal")} /></label>
          <div role="tablist" aria-label="Вид текста" className="relative flex gap-1 self-start rounded-full border border-line bg-surface p-1">
            <Glider className="rounded-full bg-ai-strong" />
            {(["text", "preview"] as const).map((k) => (
              <button key={k} type="button" role="tab" aria-selected={tab === k} onClick={() => setTab(k)} className={cn("relative h-9 rounded-full px-4 text-sm font-medium transition-colors", tab === k ? "text-surface" : "text-text-2 hover:text-text")}>{k === "text" ? "Текст" : "Предпросмотр"}</button>
            ))}
          </div>
          {tab === "text" ? (
            <div className="flex flex-col gap-2">
              <MarkdownToolbar target={body} value={a.body} onChange={(v) => set({ body: v })} />
              <label htmlFor="article-body" className="sr-only">Текст статьи</label>
              <textarea id="article-body" ref={body} value={a.body} onChange={(e) => set({ body: e.target.value })} rows={24} className="min-h-[420px] w-full resize-y rounded-2xl border border-line-strong bg-bg p-4 font-mono text-sm leading-relaxed outline-none focus:border-ai" placeholder={"## Раздел\n\nТекст абзаца. **Жирный**, [ссылка](https://…)."} />
              <p className="text-xs text-text-2">{"Разметка Markdown: «## » — раздел (попадёт в оглавление), «- » — список, «> » — цитата."}</p>
            </div>
          ) : (
            <div className="article-body rounded-2xl border border-line bg-surface p-6" data-testid="article-preview" dangerouslySetInnerHTML={{ __html: preview }} />
          )}
        </div>
        <aside className="flex flex-col gap-4">
          <label className="flex flex-col gap-1.5 text-sm font-medium">
            Адрес страницы
            <div className="flex gap-2">
              <input value={a.slug} onChange={(e) => set({ slug: e.target.value.toLowerCase() })} className={cn(field, "font-mono text-sm font-normal")} />
              <Button type="button" size="sm" variant="secondary" onClick={() => set({ slug: slugify(a.title) })}>Из заголовка</Button>
            </div>
            <span className="text-xs font-normal text-text-2">/articles/{a.slug}</span>
          </label>
          <div className="flex flex-col gap-1.5 text-sm font-medium">
            Обложка
            {a.cover ? (
              <div className="relative">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={a.cover} alt="Обложка" className="aspect-[16/9] w-full rounded-xl object-cover" />
                <button type="button" onClick={() => set({ cover: "" })} aria-label="Убрать обложку" className="absolute right-2 top-2 grid size-8 place-items-center rounded-full bg-surface/90"><X className="size-4" /></button>
              </div>
            ) : (
              <button type="button" onClick={() => cover.current?.click()} className="flex aspect-[16/9] items-center justify-center gap-2 rounded-xl border-2 border-dashed border-line text-text-2 hover:border-ai/60"><ImagePlus className="size-5" />Загрузить обложку</button>
            )}
            <input ref={cover} type="file" accept="image/png,image/jpeg,image/webp,image/gif" className="sr-only" aria-label="Файл обложки" onChange={(e) => setCover(e.target.files?.[0])} />
          </div>
          <label className="flex flex-col gap-1.5 text-sm font-medium">SEO-заголовок <span className="text-xs font-normal text-text-2">{a.seoTitle.length}/70</span><input value={a.seoTitle} onChange={(e) => set({ seoTitle: e.target.value })} maxLength={70} className={cn(field, "font-normal")} /></label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">SEO-описание <span className="text-xs font-normal text-text-2">{a.seoDescription.length}/200</span><textarea value={a.seoDescription} onChange={(e) => set({ seoDescription: e.target.value })} maxLength={200} rows={3} className="w-full resize-none rounded-xl border border-line-strong bg-bg px-3 py-2 font-normal outline-none focus:border-ai" /></label>
          <label className="flex flex-col gap-1.5 text-sm font-medium">Теги через запятую<input value={tags} onChange={(e) => { setTags(e.target.value); setDirty(true); }} className={cn(field, "font-normal")} placeholder="аренда, недвижимость" /></label>
          <fieldset className="flex flex-col gap-1.5">
            <legend className="mb-1 text-sm font-medium">Связанные шаблоны</legend>
            {templates.map((t) => (
              <label key={t.slug} className="flex items-center gap-2 text-sm">
                <input type="checkbox" checked={a.templates.includes(t.slug)} onChange={(e) => set({ templates: e.target.checked ? [...a.templates, t.slug] : a.templates.filter((s) => s !== t.slug) })} className="size-4 accent-[var(--ai-strong)]" />
                {t.title}
              </label>
            ))}
          </fieldset>
        </aside>
      </div>
      <Modal open={confirm} onClose={() => setConfirm(false)} title="Удалить статью?" footer={<><Button variant="ghost" onClick={() => setConfirm(false)}>Отмена</Button><Button variant="danger" onClick={remove} loading={busy === "delete"}>Удалить</Button></>}>
        <p className="text-text-2">Статья «{a.title}» будет удалена без возможности восстановления.</p>
      </Modal>
    </>
  );
}
