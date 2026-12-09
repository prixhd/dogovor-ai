"use client";

import { useEffect, useState } from "react";
import { Copy, Download, ShieldCheck } from "lucide-react";
import { Logo } from "@/components/layout/Logo";
import { Button } from "@/components/ui/Button";
import { Checkbox, Input } from "@/components/ui/Field";
import { api, ApiError } from "@/lib/api";
import { backupCodesText, formatBackupCode, type MfaSetup } from "@/lib/mfa";

type Props = {
  enrolled: boolean;
  email: string;
  onDone: () => void;
  /** Re-reads the status when the server state differs from what we show. */
  onStale: () => void;
  /** Cover the open page (the confirmation expired mid-work) instead of replacing it. */
  overlay?: boolean;
};

/**
 * Shown until the second factor is confirmed in this session: first
 * enrolment (QR, code, backup codes) or a code check.
 */
export function MfaGate({ enrolled, email, onDone, onStale, overlay }: Props) {
  return (
    <div
      role={overlay ? "dialog" : undefined}
      aria-modal={overlay || undefined}
      aria-label={overlay ? "Подтверждение входа" : undefined}
      className={overlay ? "fixed inset-0 z-[60] grid place-items-center overflow-y-auto bg-ink-block/45 px-4 py-10" : "grid min-h-dvh place-items-center bg-[color-mix(in_srgb,var(--surface-2)_70%,var(--bg))] px-4 py-10"}
    >
      <div className="w-full max-w-md rounded-3xl border border-line bg-surface p-6 shadow-soft sm:p-8">
        <div className="mb-6 flex items-center justify-between">
          <Logo />
          <ShieldCheck className="size-6 text-ai" aria-hidden />
        </div>
        {overlay && <p className="mb-5 rounded-xl bg-surface-2 px-4 py-3 text-sm text-text-2">Подтверждение входа истекло. Введите код: страница под этим окном и несохранённые изменения останутся на месте.</p>}
        {enrolled ? <Verify onDone={onDone} onStale={onStale} /> : <Enrol email={email} onDone={onDone} onStale={onStale} />}
      </div>
    </div>
  );
}

/** Announces errors to screen readers (the visible text sits under the field). */
function Announce({ text }: { text: string }) {
  return <p className="sr-only" role="alert">{text}</p>;
}

/** Seconds before the enrolment email may be sent again (owner 09.12). The
 *  server still allows at most three per hour; past that the 429 text shows. */
export const RESEND_AFTER = 60;

function errorText(e: unknown) {
  return e instanceof Error ? e.message : "Что-то пошло не так. Попробуйте ещё раз.";
}

function Verify({ onDone, onStale }: { onDone: () => void; onStale: () => void }) {
  const [backup, setBackup] = useState(false);
  const [code, setCode] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      await api("/auth/mfa/verify", { method: "POST", json: { code: backup ? code.trim() : code.replace(/\s/g, "") } });
      onDone();
    } catch (err) {
      // The enrolment is gone (reset, or the server key changed): enrol again.
      if (err instanceof ApiError && err.code === "mfa_not_enabled") return onStale();
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <div>
        <h1 className="font-display text-2xl font-bold">Подтвердите вход</h1>
        <p className="mt-2 text-text-2">
          {backup ? "Введите один из резервных кодов. После входа он перестанет действовать." : "Введите шестизначный код из приложения-аутентификатора."}
        </p>
      </div>
      <Input
        key={backup ? "backup" : "totp"}
        label={backup ? "Резервный код" : "Код из приложения"}
        value={code}
        onChange={(e) => setCode(e.target.value)}
        inputMode={backup ? "text" : "numeric"}
        autoComplete="one-time-code"
        maxLength={backup ? 16 : 7}
        error={error}
        autoFocus
        required
      />
      <Announce text={error} />
      <Button type="submit" loading={busy}>Войти в админку</Button>
      <button type="button" className="text-sm text-text-2 underline-offset-4 hover:text-text hover:underline" onClick={() => { setBackup(!backup); setCode(""); setError(""); }}>
        {backup ? "Ввести код из приложения" : "Нет телефона? Ввести резервный код"}
      </button>
    </form>
  );
}

function Enrol({ email, onDone, onStale }: { email: string; onDone: () => void; onStale: () => void }) {
  const [setup, setSetup] = useState<MfaSetup | null>(null);
  const [qr, setQr] = useState("");
  const [qrFailed, setQrFailed] = useState(false);
  const [code, setCode] = useState("");
  const [codes, setCodes] = useState<string[] | null>(null);
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  // The one-time link from the email (09.12): a password alone does not
  // open enrolment. The gate renders only after the status loaded, in the
  // browser, so reading the address here is safe.
  const [token] = useState(() => (typeof window === "undefined" ? "" : (new URLSearchParams(window.location.search).get("token") ?? "")));
  // When the last link email went out (null: not yet), and a clock for the
  // resend countdown that ticks only while the countdown runs.
  const [sentAt, setSentAt] = useState<number | null>(null);
  const [now, setNow] = useState(0);
  const left = sentAt === null ? 0 : Math.max(0, RESEND_AFTER - Math.floor((now - sentAt) / 1000));
  const counting = left > 0;
  useEffect(() => {
    if (!counting) return;
    const t = setInterval(() => setNow(Date.now()), 1000);
    return () => clearInterval(t);
  }, [counting]);

  useEffect(() => {
    if (token) window.history.replaceState(null, "", window.location.pathname);
  }, [token]);

  useEffect(() => {
    if (!setup) return;
    let live = true;
    // Loaded only here, when a staff member sets up 2FA: every admin page
    // carried ~12 kB of it before (review 08.12).
    // Started from a resolved promise, so a loader that throws at once (a
    // stale or blocked chunk, seen 09.12) becomes a rejection here instead of
    // an error thrown from the effect, which took down the whole admin page.
    // Without the picture the key below still works.
    Promise.resolve()
      .then(() => import("qrcode"))
      .then((m) => m.default.toDataURL(setup.url, { margin: 1, width: 220 }))
      .then(
        (u) => live && setQr(u),
        () => live && setQrFailed(true),
      );
    return () => {
      live = false;
    };
  }, [setup]);

  const start = async () => {
    setBusy(true);
    setError("");
    try {
      setSetup(await api<MfaSetup>("/auth/mfa/setup", { method: "POST", json: { token } }));
    } catch (err) {
      // Enrolled meanwhile (another tab): switch to the code check.
      if (err instanceof ApiError && err.code === "mfa_enabled") return onStale();
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  const sendLink = async () => {
    setBusy(true);
    setError("");
    try {
      await api("/auth/mfa/link", { method: "POST" });
      const t = Date.now();
      setSentAt(t);
      setNow(t);
    } catch (err) {
      if (err instanceof ApiError && err.code === "mfa_enabled") return onStale();
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  const enable = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    try {
      const res = await api<{ backupCodes: string[] }>("/auth/mfa/enable", { method: "POST", json: { code: code.replace(/\s/g, ""), token } });
      setCodes(res.backupCodes);
    } catch (err) {
      setError(errorText(err));
    } finally {
      setBusy(false);
    }
  };

  if (codes) return <BackupCodes codes={codes} email={email} onDone={onDone} />;

  if (!setup) {
    return (
      <div className="flex flex-col gap-5">
        <div>
          <h1 className="font-display text-2xl font-bold">Двухфакторный вход</h1>
          <p className="mt-2 text-text-2">
            Для работы в админке нужен второй фактор: код из приложения на телефоне (Яндекс Ключ, Google Authenticator или любое другое для TOTP).
            Это защищает админку, даже если пароль украдут.
          </p>
        </div>
        {error && <p role="alert" className="text-sm text-danger">{error}</p>}
        {token ? (
          <Button onClick={start} loading={busy}>Подключить</Button>
        ) : sentAt !== null ? (
          <>
            <p role="status" className="rounded-xl bg-surface-2 px-4 py-3 text-sm">
              Письмо со ссылкой отправлено на <span className="font-medium">{email}</span>. Откройте ссылку в этом браузере: она действует 1 час.
              Письма нет? Проверьте папку «Спам».
            </p>
            {/* Not a live region: a countdown announced every second is noise. */}
            {counting ? (
              <p className="text-sm text-text-2">Отправить ещё раз можно через {left} с</p>
            ) : (
              <Button variant="secondary" onClick={sendLink} loading={busy}>Отправить ещё раз</Button>
            )}
          </>
        ) : (
          <>
            <p className="text-sm text-text-2">Для защиты подключение открывается только по ссылке, которая придёт на вашу почту {email}.</p>
            <Button onClick={sendLink} loading={busy}>Отправить ссылку на почту</Button>
          </>
        )}
      </div>
    );
  }

  return (
    <form onSubmit={enable} className="flex flex-col gap-5">
      <div>
        <h1 className="font-display text-2xl font-bold">Отсканируйте QR-код</h1>
        <p className="mt-2 text-text-2">Откройте приложение-аутентификатор, добавьте аккаунт по QR-коду и введите код, который оно покажет.</p>
      </div>
      {/* QR codes must sit on white to be scannable, in both themes */}
      <div className="grid place-items-center rounded-2xl bg-white p-3">
        {qr ? (
          // eslint-disable-next-line @next/next/no-img-element -- a generated data URL, nothing to optimise
          <img src={qr} alt="QR-код для приложения-аутентификатора" width={220} height={220} />
        ) : qrFailed ? (
          // Dark text on the white QR box in both themes (theme text tokens turn light in dark mode).
          <p role="status" className="max-w-[220px] py-6 text-center text-sm text-neutral-700">QR-код не загрузился. Добавьте аккаунт в приложении вручную по ключу ниже.</p>
        ) : (
          <div className="size-[220px]" />
        )}
      </div>
      <div className="text-sm text-text-2">
        Не сканируется? Введите ключ вручную:
        <code data-testid="mfa-secret" className="mt-1 block break-all rounded-lg bg-surface-2 px-3 py-2 font-mono text-text">{setup.secret}</code>
      </div>
      <Input label="Код из приложения" value={code} onChange={(e) => setCode(e.target.value)} inputMode="numeric" autoComplete="one-time-code" maxLength={7} error={error} required />
      <Announce text={error} />
      <Button type="submit" loading={busy}>Подтвердить</Button>
    </form>
  );
}

function BackupCodes({ codes, email, onDone }: { codes: string[]; email: string; onDone: () => void }) {
  const [saved, setSaved] = useState(false);
  const [copied, setCopied] = useState(false);
  const text = backupCodesText(codes, email);

  const download = () => {
    const url = URL.createObjectURL(new Blob([text], { type: "text/plain;charset=utf-8" }));
    const a = document.createElement("a");
    a.href = url;
    a.download = "dogovor-ai-backup-codes.txt";
    a.click();
    URL.revokeObjectURL(url);
  };
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };

  return (
    <div className="flex flex-col gap-5">
      <div>
        <h1 className="font-display text-2xl font-bold">Сохраните резервные коды</h1>
        <p className="mt-2 text-text-2">Они понадобятся, если телефон потеряется. Каждый код работает один раз. Больше мы их не покажем.</p>
      </div>
      <ul data-testid="mfa-backup-codes" className="grid grid-cols-2 gap-2 rounded-2xl bg-surface-2 p-4 font-mono text-ui">
        {codes.map((c) => <li key={c}>{formatBackupCode(c)}</li>)}
      </ul>
      <div className="flex flex-wrap gap-2">
        <Button type="button" variant="secondary" size="sm" onClick={download}><Download className="size-4" />Скачать</Button>
        <Button type="button" variant="secondary" size="sm" onClick={copy}><Copy className="size-4" />{copied ? "Скопировано" : "Скопировать"}</Button>
      </div>
      <p className="sr-only" role="status">{copied ? "Коды скопированы" : ""}</p>
      <label className="flex items-center gap-3 text-sm">
        <Checkbox checked={saved} onChange={(e) => setSaved(e.target.checked)} />
        Коды сохранены в надёжном месте
      </label>
      <Button disabled={!saved} onClick={onDone}>Продолжить</Button>
    </div>
  );
}
