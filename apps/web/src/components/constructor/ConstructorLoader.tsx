"use client";

import { useRouter } from "next/navigation";
import { useEffect, useState } from "react";
import { AlertTriangle } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/Card";
import { api } from "@/lib/api";
import { docHref } from "@/lib/aiSection";
import { needsVersion, type Template } from "@/lib/template";
import { Constructor, type Mode } from "./Constructor";

/** `template` is the published version, or null when the template is unpublished. */
type Props = { template: Template | null; slug: string; docId: string | null; initialMode?: Mode; lawyerChat?: boolean; fromAI?: boolean };

/**
 * Opens a saved document in the template version it was created with; new
 * documents use the published version passed from the server.
 */
export function ConstructorLoader({ template, slug, docId, initialMode, lawyerChat, fromAI }: Props) {
  const [tpl, setTpl] = useState<Template | null>(docId ? null : template);
  const [error, setError] = useState("");
  const router = useRouter();

  useEffect(() => {
    if (!docId) return;
    let cancelled = false;
    (async () => {
      try {
        const { document } = await api<{ document: { id: string; templateSlug: string; templateVersion: number; checkFindings?: unknown } }>(`/documents/${docId}`);
        if (document.templateSlug !== slug) {
          // An AI document or another template: open it where it belongs.
          if (!cancelled) router.replace(docHref(document));
          return;
        }
        const v = needsVersion(template, document);
        if (v === null && template) {
          if (!cancelled) setTpl(template);
          return;
        }
        if (v === null) throw new Error("Шаблон документа больше не доступен");
        const r = await api<{ template: Template }>(`/templates/${slug}?version=${v}`);
        if (!cancelled) setTpl(r.template);
      } catch (e) {
        if (cancelled) return;
        // Missing or foreign documents are reported by the constructor itself.
        if (e instanceof Error && e.message.includes("Шаблон")) {
          setError("Шаблон документа больше не доступен");
        } else if (template) {
          setTpl(template);
        } else {
          setError(e instanceof Error ? e.message : "Документ не найден");
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [docId, template, slug, router]);

  if (error) {
    return (
      <div className="mx-auto flex max-w-lg flex-col items-center gap-4 px-4 py-24 text-center">
        <AlertTriangle className="size-10 text-danger" />
        <h1 className="font-display text-2xl font-bold">Документ не открылся</h1>
        <p className="text-text-2">{error}</p>
        <LinkButton href={template ? `/c/${slug}` : "/catalog"}>{template ? "Начать новый" : "В каталог"}</LinkButton>
      </div>
    );
  }
  if (!tpl) {
    return (
      <div className="mx-auto grid max-w-[1600px] gap-6 px-4 py-6 sm:px-6 lg:grid-cols-[440px_1fr]" aria-busy="true">
        <div className="flex flex-col gap-4"><Skeleton className="h-56" /><Skeleton className="h-96" /></div>
        <div className="rounded-3xl bg-surface-2/60 p-8"><Skeleton className="mx-auto h-[800px] max-w-[760px] !bg-white" /></div>
      </div>
    );
  }
  return <Constructor template={tpl} publishedVersion={template?.version} docId={docId} initialMode={initialMode} lawyerChat={lawyerChat} fromAI={fromAI} />;
}
