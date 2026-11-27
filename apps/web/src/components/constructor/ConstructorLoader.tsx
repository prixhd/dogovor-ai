"use client";

import { useEffect, useState } from "react";
import { AlertTriangle } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/Card";
import { api } from "@/lib/api";
import { needsVersion, type Template } from "@/lib/template";
import { Constructor, type Mode } from "./Constructor";

type Props = { template: Template; docId: string | null; initialMode?: Mode };

/**
 * Opens a saved document in the template version it was created with; new
 * documents use the published version passed from the server.
 */
export function ConstructorLoader({ template, docId, initialMode }: Props) {
  const [tpl, setTpl] = useState<Template | null>(docId ? null : template);
  const [error, setError] = useState("");

  useEffect(() => {
    if (!docId) return;
    let cancelled = false;
    (async () => {
      try {
        const { document } = await api<{ document: { templateVersion: number } }>(`/documents/${docId}`);
        const v = needsVersion(template, document);
        if (v === null) {
          if (!cancelled) setTpl(template);
          return;
        }
        const r = await api<{ template: Template }>(`/templates/${template.slug}?version=${v}`);
        if (!cancelled) setTpl(r.template);
      } catch (e) {
        if (cancelled) return;
        // Missing or foreign documents are reported by the constructor itself.
        if (e instanceof Error && "status" in e && (e as { status: number }).status === 404 && e.message.includes("Шаблон")) {
          setError("Шаблон документа больше не доступен");
        } else {
          setTpl(template);
        }
      }
    })();
    return () => {
      cancelled = true;
    };
  }, [docId, template]);

  if (error) {
    return (
      <div className="mx-auto flex max-w-lg flex-col items-center gap-4 px-4 py-24 text-center">
        <AlertTriangle className="size-10 text-danger" />
        <h1 className="font-display text-2xl font-bold">Документ не открылся</h1>
        <p className="text-text-2">{error}</p>
        <LinkButton href={`/c/${template.slug}`}>Начать новый</LinkButton>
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
  return <Constructor template={tpl} publishedVersion={template.version} docId={docId} initialMode={initialMode} />;
}
