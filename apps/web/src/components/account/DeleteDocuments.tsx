"use client";

import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { Button } from "@/components/ui/Button";
import { Modal } from "@/components/ui/Modal";

type Props = {
  ids: string[];
  onClose: () => void;
  onDelete: (ids: string[], linked: boolean) => void;
};

export function DeleteDocuments({ ids, onClose, onDelete }: Props) {
  const [count, setCount] = useState<number>();
  const [failed, setFailed] = useState(false);
  const [linked, setLinked] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    Promise.all(ids.map(id => api<{ requests: number }>(`/documents/${id}/links`, {
      signal: controller.signal, cache: "no-store",
    }))).then(rows => {
      if (!controller.signal.aborted) setCount(rows.reduce((total, row) => total + row.requests, 0));
    }).catch(() => {
      if (!controller.signal.aborted) setFailed(true);
    });
    return () => controller.abort();
  }, [ids]);
  return <Modal open onClose={onClose}
    title={ids.length > 1 ? `Удалить документы (${ids.length})?` : "Удалить документ?"}
    footer={<><Button variant="ghost" onClick={onClose}>Отмена</Button>
      <Button variant="danger" disabled={count === undefined} onClick={() => onDelete(ids, linked)}>Удалить</Button></>}>
    <p className="text-text-2">Удаление нельзя отменить. Файлы, которые вы уже скачали, останутся у вас.</p>
    {failed ? <p role="alert" className="mt-3 text-danger">Не удалось проверить связанные обращения. Закройте окно и попробуйте снова.</p>
      : count === undefined ? <p role="status">Проверяем обращения…</p>
      : count > 0 && <div className="mt-3 grid gap-2">
        <p>Копии документов останутся в обращениях к юристу ({count}), если не удалить их вместе.</p>
        <label><input type="checkbox" checked={linked} onChange={event => setLinked(event.target.checked)} /> Удалить также все связанные обращения, копии и переписку</label>
      </div>}
  </Modal>;
}
