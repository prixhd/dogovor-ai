"use client";

import { useRouter, useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { PrivacyControls } from "@/components/account/PrivacyControls";
import { PageHead } from "@/components/account/AccountShell";
import { ThemeToggle } from "@/components/layout/ThemeToggle";
import { Button } from "@/components/ui/Button";
import { PasswordInput } from "@/components/ui/PasswordInput";
import { Modal } from "@/components/ui/Modal";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { announceSignOut } from "@/lib/drafts";

export default function SettingsPage() {
  return (
    <Suspense>
      <Settings />
    </Suspense>
  );
}

// Where a Yandex-only account signs in again before deleting itself.
const yandexReauth = `/api/auth/yandex/start?next=${encodeURIComponent("/account/settings?delete=1")}`;

function Settings() {
  const { user, refresh } = useAuth();
  const router = useRouter();
  const params = useSearchParams();
  const [confirmOut, setConfirmOut] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [secret, setSecret] = useState("");
  const [error, setError] = useState("");
  const [outError, setOutError] = useState("");
  const [needReauth, setNeedReauth] = useState(false);
  const [busy, setBusy] = useState(false);

  // Back from the Yandex sign-in: continue the deletion.
  useEffect(() => {
    if (params.get("delete") === "1") {
      setDeleting(true);
      window.history.replaceState(null, "", window.location.pathname);
    }
  }, [params]);

  const leaveSite = async () => {
    announceSignOut();
    await refresh();
    router.push("/");
  };

  const logoutAll = async () => {
    setBusy(true);
    setOutError("");
    try {
      await api("/auth/logout-all", { method: "POST" });
      await leaveSite();
    } catch (e) {
      setOutError(e instanceof Error ? e.message : "Не получилось. Попробуйте ещё раз.");
    } finally {
      setBusy(false);
    }
  };

  const deleteAccount = async () => {
    setBusy(true);
    setError("");
    try {
      await api("/auth/account", { method: "DELETE", json: user?.hasPassword ? { password: secret } : {} });
      await leaveSite();
    } catch (e) {
      if (e instanceof ApiError && e.code === "reauth") setNeedReauth(true);
      setError(e instanceof ApiError ? (e.fields?.password ?? e.message) : "Сеть недоступна. Попробуйте ещё раз.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <PageHead crumbs={["Кабинет", "Настройки"]} title="Настройки" />
      <div className="flex max-w-2xl flex-col gap-4 px-5 py-6 sm:px-8">
        <section className="rounded-2xl border border-line p-5">
          <h2 className="font-display font-bold">Профиль</h2>
          <dl className="mt-3 grid grid-cols-[120px_1fr] gap-y-2 text-ui">
            <dt className="text-text-2">Имя</dt><dd>{user?.name || "не указано"}</dd>
            <dt className="text-text-2">Почта</dt><dd>{user?.email} {user && <span className="text-sm text-text-2">({user.emailVerified ? "подтверждена" : "не подтверждена"})</span>}</dd>
          </dl>
        </section>
        <section className="flex items-center justify-between rounded-2xl border border-line p-5">
          <div><h2 className="font-display font-bold">Тема оформления</h2><p className="text-sm text-text-2">Светлая или тёмная</p></div>
          <ThemeToggle />
        </section>
        <PrivacyControls />
        <section className="flex flex-col gap-3 rounded-2xl border border-line p-5 sm:flex-row sm:items-center sm:justify-between">
          <div><h2 className="font-display font-bold">Сеансы</h2><p className="text-sm text-text-2">Выйти на всех устройствах, где вы входили, включая это.</p></div>
          <Button variant="secondary" onClick={() => setConfirmOut(true)}>Выйти на всех устройствах</Button>
        </section>
        <section className="flex flex-col gap-3 rounded-2xl border border-danger/30 p-5 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="font-display font-bold">Удаление аккаунта</h2>
            <p className="text-sm text-text-2">Аккаунт и связанные данные удаляются из рабочей базы. Записи в журнале действий могут остаться. Плановый срок хранения резервных копий — 14 дней.</p>
          </div>
          <Button variant="danger" onClick={() => { setSecret(""); setError(""); setDeleting(true); }}>Удалить аккаунт</Button>
        </section>
      </div>
      <Modal
        open={confirmOut}
        onClose={() => setConfirmOut(false)}
        title="Выйти на всех устройствах?"
        footer={<><Button variant="ghost" onClick={() => setConfirmOut(false)}>Отмена</Button><Button loading={busy} onClick={logoutAll}>Выйти везде</Button></>}
      >
        <p className="text-text-2">Все сеансы завершатся, в том числе этот. Войти снова можно будет с паролем или через Яндекс.</p>
        {outError && <p role="alert" className="mt-3 text-sm text-danger">{outError}</p>}
      </Modal>
      <Modal
        open={deleting}
        onClose={() => setDeleting(false)}
        title="Удалить аккаунт навсегда?"
        footer={<><Button variant="ghost" onClick={() => setDeleting(false)}>Отмена</Button><Button variant="danger" loading={busy} disabled={user?.hasPassword ? !secret : needReauth} onClick={deleteAccount}>Удалить навсегда</Button></>}
      >
        <div className="flex flex-col gap-4">
          <p className="text-text-2">Будут удалены аккаунт, все документы, карточки сторон, история ИИ и обращения с копиями документов. Восстановить их будет нельзя. Скачайте нужные документы заранее.</p>
          {user?.hasPassword ? (
            <PasswordInput label="Пароль" autoComplete="current-password" value={secret} onChange={(e) => setSecret(e.target.value)} error={error} />
          ) : needReauth ? (
            <div className="flex flex-col gap-2">
              <p role="alert" className="text-sm text-danger">{error}</p>
              <a href={yandexReauth} className="font-medium text-accent-text hover:underline">Войти через Яндекс ещё раз</a>
            </div>
          ) : (
            <>
              <p className="text-sm text-text-2">Вы входите через Яндекс: если вход был давно, попросим войти ещё раз.</p>
              {error && <p role="alert" className="text-sm text-danger">{error}</p>}
            </>
          )}
        </div>
      </Modal>
    </>
  );
}
