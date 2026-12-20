"use client";

import { useEffect, useState } from "react";
import { api, throwApiError } from "@/lib/api";
import { clearQuestionnaires } from "@/lib/drafts";
import { Button } from "@/components/ui/Button";

type Privacy = {
  retentionActive: boolean;
  historyDays: number;
  sessions: { id: string; current: boolean; lastSeen: string; expiresAt: string }[];
};

export function PrivacyControls() {
  const [data, setData] = useState<Privacy>();
  const [days, setDays] = useState(90);
  const [busy, setBusy] = useState(false);
  const [message, setMessage] = useState("");
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    api<Privacy>("/privacy", { signal: controller.signal, cache: "no-store" }).then(result => {
      if (controller.signal.aborted) return;
      setData(result);
      setDays(result.historyDays);
    }).catch(() => {
      if (!controller.signal.aborted) setError("Не удалось загрузить настройки. Обновите страницу.");
    });
    return () => controller.abort();
  }, []);

  async function run(action: () => Promise<void>, success: string) {
    setBusy(true);
    setError("");
    setMessage("");
    try {
      await action();
      setMessage(success);
    } catch (e) {
      setError(e instanceof Error ? e.message : "Не удалось выполнить действие.");
    } finally {
      setBusy(false);
    }
  }

  return <section id="privacy" className="grid gap-4 rounded-2xl border border-line p-5 text-sm" aria-busy={busy}>
    <h2 className="font-display text-base font-bold">Конфиденциальность и данные</h2>
    {!data && !error && <p>Загрузка настроек…</p>}
    {data && <>
      {!data.retentionActive && <p className="text-text-2">Новые сроки пока действуют в режиме предварительного подсчёта. Автоматическое удаление по ним отключено.</p>}
      <div className="flex flex-wrap items-end gap-2">
        <label className="grid gap-1 font-medium">Хранить историю ИИ
          <select className="rounded-xl border border-line bg-surface p-2" value={days} disabled={busy} onChange={e => setDays(Number(e.target.value))}>
            <option value="30">30 дней</option><option value="90">90 дней</option>
            <option value="180">180 дней</option><option value="0">Не сохранять</option>
          </select>
        </label>
        <Button size="sm" disabled={busy || data.historyDays === days} onClick={() => run(async () => {
          await api("/privacy", { method: "PATCH", json: { historyDays: days } });
          setData({ ...data, historyDays: days });
        }, "Настройка сохранена.")}>Сохранить срок</Button>
      </div>
      <p className="text-text-2">{days ? "Срок отсчитывается от последнего сообщения. При сокращении срока старые диалоги могут исчезнуть при следующей очистке." : "Новые сообщения не сохраняются после отключения. Прежняя история остаётся до очистки. Удалить её можно отдельно."} Сохранённые документы останутся в кабинете.</p>
      <div className="flex flex-wrap gap-2">
        <Button variant="secondary" size="sm" disabled={busy} onClick={() => {
          if (window.confirm("Удалить все диалоги ИИ? Отменить удаление нельзя.")) void run(async () => {
            await api("/privacy/history", { method: "DELETE" });
          }, "История ИИ удалена.");
        }}>Удалить историю ИИ</Button>
        <Button variant="secondary" size="sm" disabled={busy} onClick={() => {
          if (window.confirm("Удалить черновики анкет в аккаунте и все локальные копии анкет в этом браузере, включая несохранённые? Открытые анкеты потребуется открыть заново. Черновики с открытым обращением останутся на сервере.")) void run(async () => {
            await api("/privacy/drafts", { method: "DELETE" });
            if (!clearQuestionnaires()) {
              throw new Error("Сервер завершил очистку. Не удалось подтвердить удаление копий в браузере или уведомить другие вкладки. Закройте открытые анкеты и повторите очистку.");
            }
          }, "Очистка выполнена. Черновики с открытым обращением сохранены в аккаунте.");
        }}>Очистить черновики</Button>
      </div>
      <div className="grid justify-items-start gap-2 border-t border-line pt-4">
        <h3 className="font-medium">Выгрузка данных аккаунта</h3>
        <p className="text-text-2">Файл JSON содержит личные сведения. Храните его в безопасном месте.</p>
        <Button variant="secondary" size="sm" disabled={busy} onClick={() => run(async () => {
          const response = await fetch("/api/privacy/export", { cache: "no-store", credentials: "same-origin" });
          if (!response.ok) await throwApiError(response);
          const url = URL.createObjectURL(await response.blob());
          const a = document.createElement("a");
          a.href = url;
          a.download = "dogovor-data.json";
          a.click();
          setTimeout(() => URL.revokeObjectURL(url), 30000);
        }, "Файл подготовлен для скачивания.")}>Скачать данные</Button>
      </div>
      <div className="grid gap-2 border-t border-line pt-4">
        <h3 className="font-medium">Активные сеансы</h3>
        {data.sessions?.map(session => <div key={session.id} className="flex flex-wrap items-center justify-between gap-2">
          <span>{session.current ? "Этот сеанс" : "Другой сеанс"} · {new Date(session.lastSeen).toLocaleString("ru-RU")}</span>
          {!session.current && <Button size="sm" variant="secondary" disabled={busy} onClick={() => run(async () => {
            await api("/privacy/sessions/" + encodeURIComponent(session.id), { method: "DELETE" });
            setData({ ...data, sessions: data.sessions.filter(s => s.id !== session.id) });
          }, "Сеанс завершён.")}>Завершить сеанс</Button>}
        </div>)}
      </div>
    </>}
    {message && <p role="status">{message}</p>}
    {error && <p role="alert" className="text-danger">{error}</p>}
  </section>;
}
