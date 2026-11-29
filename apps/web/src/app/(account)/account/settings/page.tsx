"use client";

import { useRouter } from "next/navigation";
import { useState } from "react";
import { PageHead } from "@/components/account/AccountShell";
import { ThemeToggle } from "@/components/layout/ThemeToggle";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Field";
import { Modal } from "@/components/ui/Modal";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { announceSignOut } from "@/lib/drafts";

export default function SettingsPage() {
  const { user, refresh } = useAuth();
  const router = useRouter();
  const [confirmOut, setConfirmOut] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [secret, setSecret] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const leaveSite = async () => {
    announceSignOut();
    await refresh();
    router.push("/");
  };

  const logoutAll = async () => {
    setBusy(true);
    try {
      await api("/auth/logout-all", { method: "POST" });
      await leaveSite();
    } finally {
      setBusy(false);
    }
  };

  const deleteAccount = async () => {
    setBusy(true);
    setError("");
    try {
      await api("/auth/account", { method: "DELETE", json: user?.hasPassword ? { password: secret } : { email: secret } });
      await leaveSite();
    } catch (e) {
      setError(e instanceof ApiError ? (e.fields?.password ?? e.fields?.email ?? e.message) : "Сеть недоступна. Попробуйте ещё раз.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <>
      <PageHead crumbs={["Кабинет", "Настройки"]} title="Настройки" />
      <div className="flex max-w-2xl flex-col gap-4 px-5 py-6 sm:px-8">
        <section className="rounded-2xl border border-line p-5">
          <h2 className="font-semibold">Профиль</h2>
          <dl className="mt-3 grid grid-cols-[120px_1fr] gap-y-2 text-[15px]">
            <dt className="text-text-2">Имя</dt><dd>{user?.name || "не указано"}</dd>
            <dt className="text-text-2">Почта</dt><dd>{user?.email} {user && <span className="text-sm text-text-2">({user.emailVerified ? "подтверждена" : "не подтверждена"})</span>}</dd>
          </dl>
        </section>
        <section className="flex items-center justify-between rounded-2xl border border-line p-5">
          <div><h2 className="font-semibold">Тема оформления</h2><p className="text-sm text-text-2">Светлая или тёмная</p></div>
          <ThemeToggle />
        </section>
        <section className="flex flex-col gap-3 rounded-2xl border border-line p-5 sm:flex-row sm:items-center sm:justify-between">
          <div><h2 className="font-semibold">Сеансы</h2><p className="text-sm text-text-2">Выйти на всех устройствах, где вы входили, включая это.</p></div>
          <Button variant="secondary" onClick={() => setConfirmOut(true)}>Выйти на всех устройствах</Button>
        </section>
        <section className="flex flex-col gap-3 rounded-2xl border border-danger/30 p-5 sm:flex-row sm:items-center sm:justify-between">
          <div>
            <h2 className="font-semibold">Удаление аккаунта</h2>
            <p className="text-sm text-text-2">Аккаунт, документы, карточки сторон и история ИИ удаляются сразу и безвозвратно.</p>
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
      </Modal>
      <Modal
        open={deleting}
        onClose={() => setDeleting(false)}
        title="Удалить аккаунт навсегда?"
        footer={<><Button variant="ghost" onClick={() => setDeleting(false)}>Отмена</Button><Button variant="danger" loading={busy} disabled={!secret} onClick={deleteAccount}>Удалить навсегда</Button></>}
      >
        <div className="flex flex-col gap-4">
          <p className="text-text-2">Будут удалены аккаунт, все документы, карточки сторон и история ИИ. Восстановить их будет нельзя. Скачайте нужные документы заранее.</p>
          {user?.hasPassword ? (
            <Input label="Пароль" type="password" autoComplete="current-password" value={secret} onChange={(e) => setSecret(e.target.value)} error={error} />
          ) : (
            <Input label="Введите адрес своей почты" type="email" value={secret} onChange={(e) => setSecret(e.target.value)} error={error} hint={user?.email} />
          )}
        </div>
      </Modal>
    </>
  );
}
