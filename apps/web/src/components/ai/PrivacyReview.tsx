"use client";

import { usePathname } from "next/navigation";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";
import { subscribePrivacyReview, type PrivacyPart, type PrivacyPreview } from "@/lib/privacyReview";

type Review = { preview: PrivacyPreview; finish: (parts: PrivacyPart[] | null) => void };

/** Every AI action pauses here before its final request. */
export function PrivacyReview() {
  const pathname = usePathname();
  const [review, setReview] = useState<Review | null>(null);
  const [parts, setParts] = useState<PrivacyPart[]>([]);
  useEffect(() => subscribePrivacyReview((next) => {
    setReview(next);
    setParts(next?.preview.parts.map((part) => ({ ...part })) ?? []);
  }), [pathname]);
  return (
    <Modal open={!!review} onClose={() => review?.finish(null)} title="Проверьте данные перед отправкой" className="max-h-[90dvh] overflow-y-auto" footer={<div className="flex min-w-0 flex-wrap justify-end gap-2">
      <Button variant="ghost" onClick={() => review?.finish(null)}>Отмена</Button>
      <Button variant="ai" className="h-auto min-h-11 max-w-full !whitespace-normal" onClick={() => review?.finish(parts)}>{review?.preview.localOnly ? "Заполнить локально" : "Отправить подготовленный текст"}</Button>
    </div>}>
      {review?.preview.localOnly
        ? <p className="text-sm text-text-2">Реквизиты распознаны на сервере приложения. Данные не будут отправлены ИИ.</p>
        : <div className="flex flex-col gap-4">
          <p className="text-sm text-text-2">Автоматическое маскирование может пропустить личные сведения. Просмотрите все фрагменты, удалите лишнее или отмените отправку. Суммы, сроки и условия нужны для ответа.</p>
          {parts.map((part, i) => <label key={part.key} className="flex flex-col gap-1 text-sm font-medium">
            {part.label}
            <textarea value={part.text} onChange={(e) => setParts((current) => current.map((p, index) => index === i ? { ...p, text: e.target.value } : p))} rows={Math.min(12, Math.max(3, part.text.split("\n").length))} className="w-full resize-y rounded-xl border border-line bg-surface px-3 py-2 font-normal text-text" />
          </label>)}
          <p className="text-xs text-text-2">Перед отправкой сервер повторно применит маскирование. Нераспознанные сведения нужно удалить самостоятельно.</p>
        </div>}
    </Modal>
  );
}
