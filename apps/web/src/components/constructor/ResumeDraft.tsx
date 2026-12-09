"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { Button } from "@/components/ui/Button";
import { api } from "@/lib/api";

type Doc = { id: string; title: string; templateSlug: string; updatedAt: string; draft?: boolean };

const fmt = new Intl.DateTimeFormat("ru-RU", { weekday: "short", day: "2-digit", month: "short", year: "numeric" });

/**
 * Offers to continue the newest account draft of this template. `active` is
 * true for a signed-in user on a form that is ready and opened without ?doc=;
 * the banner goes away as soon as the form has its own document (`savedId`).
 */
export function ResumeDraft({ slug, active, savedId }: { slug: string; active: boolean; savedId: string | null }) {
  const router = useRouter();
  const [draft, setDraft] = useState<Doc | null>(null);
  const [dismissed, setDismissed] = useState(false);
  const eligible = active && !savedId;

  useEffect(() => {
    if (!eligible) return;
    let cancelled = false;
    api<{ documents: Doc[] }>("/documents")
      .then((r) => {
        if (cancelled) return;
        // The list is newest first, but do not rely on it.
        const mine = (r.documents ?? []).filter((x) => x.templateSlug === slug && x.draft === true);
        mine.sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt));
        setDraft(mine[0] ?? null);
      })
      .catch(() => {});
    return () => {
      cancelled = true;
    };
    // Fetched once per template; later savedId changes only hide the banner.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [slug, active]);

  if (!eligible || !draft || dismissed) return null;

  return (
    <div role="status" className="flex flex-col gap-3 rounded-2xl border border-line bg-surface p-4">
      <p className="text-sm">У вас есть черновик «{draft.title}» от {fmt.format(new Date(draft.updatedAt))}.</p>
      <div className="flex flex-wrap gap-2">
        <Button size="sm" onClick={() => router.push(`/c/${slug}?doc=${draft.id}`)}>Продолжить</Button>
        <Button size="sm" variant="ghost" onClick={() => setDismissed(true)}>Начать заново</Button>
      </div>
    </div>
  );
}
