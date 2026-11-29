"use client";

import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { CheckCircle2, MailCheck } from "lucide-react";
import { Button } from "@/components/ui/Button";
import { Input } from "@/components/ui/Field";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";

function Heading({ title, text }: { title: string; text: string }) {
  return (
    <div>
      <h1 className="font-display text-3xl font-extrabold tracking-tight">{title}</h1>
      <p className="mt-2 text-text-2">{text}</p>
    </div>
  );
}

function Alert({ text }: { text: string }) {
  return text ? <p role="alert" className="rounded-xl bg-[#fde3df] px-4 py-3 text-sm text-[#b8392f] dark:bg-[#3a1f1d] dark:text-[#ff9d93]">{text}</p> : null;
}

const errText = (e: unknown) => (e instanceof Error ? e.message : "Сеть недоступна. Попробуйте ещё раз.");

/** Asks for the address and always answers the same way (no enumeration). */
export function ForgotForm() {
  const [email, setEmail] = useState("");
  const [sent, setSent] = useState(false);
  const [error, setError] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    setFieldError("");
    try {
      await api("/auth/password/forgot", { method: "POST", json: { email: email.trim() } });
      setSent(true);
    } catch (err) {
      if (err instanceof ApiError && err.fields?.email) setFieldError(err.fields.email);
      else setError(errText(err));
    } finally {
      setBusy(false);
    }
  };

  if (sent) {
    return (
      <div className="flex animate-rise flex-col gap-6">
        <MailCheck className="size-10 text-ai" aria-hidden />
        <Heading title="Проверьте почту" text={`Если адрес ${email.trim()} зарегистрирован, мы отправили на него ссылку для нового пароля. Она действует 1 час. Письмо может прийти через пару минут; загляните в «Спам».`} />
        <Link href="/login" className="text-sm font-medium text-accent hover:underline">Вернуться ко входу</Link>
      </div>
    );
  }
  return (
    <form onSubmit={submit} className="flex animate-rise flex-col gap-6" noValidate>
      <Heading title="Забыли пароль?" text="Укажите почту аккаунта: пришлём ссылку, чтобы задать новый пароль." />
      <Input label="Почта" type="email" autoComplete="email" required value={email} onChange={(e) => setEmail(e.target.value)} error={fieldError} placeholder="you@example.ru" />
      <Alert text={error} />
      <Button type="submit" size="lg" loading={busy}>Отправить ссылку</Button>
      <Link href="/login" className="text-center text-sm text-text-2 hover:text-text hover:underline">Вспомнили пароль? Войти</Link>
    </form>
  );
}

/** Sets a new password with the token from the email. */
export function ResetForm() {
  const token = useSearchParams().get("token") ?? "";
  const [password, setPassword] = useState("");
  const [done, setDone] = useState(false);
  const [error, setError] = useState("");
  const [fieldError, setFieldError] = useState("");
  const [busy, setBusy] = useState(false);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError("");
    setFieldError("");
    try {
      await api("/auth/password/reset", { method: "POST", json: { token, password } });
      setDone(true);
    } catch (err) {
      if (err instanceof ApiError && err.fields?.password) setFieldError(err.fields.password);
      else setError(errText(err));
    } finally {
      setBusy(false);
    }
  };

  if (done) {
    return (
      <div className="flex animate-rise flex-col gap-6">
        <CheckCircle2 className="size-10 text-success" aria-hidden />
        <Heading title="Пароль изменён" text="Мы завершили все сеансы на других устройствах. Войдите с новым паролем." />
        <Link href="/login" className="font-medium text-accent hover:underline">Войти</Link>
      </div>
    );
  }
  return (
    <form onSubmit={submit} className="flex animate-rise flex-col gap-6" noValidate>
      <Heading title="Новый пароль" text="Придумайте пароль для входа на договор.ai." />
      <Input label="Новый пароль" type="password" autoComplete="new-password" required value={password} onChange={(e) => setPassword(e.target.value)} error={fieldError} hint="Не короче 8 символов" />
      <Alert text={token ? error : "В ссылке нет кода. Откройте ссылку из письма целиком или запросите новую."} />
      <Button type="submit" size="lg" loading={busy} disabled={!token}>Сохранить пароль</Button>
      <Link href="/forgot" className="text-center text-sm text-text-2 hover:text-text hover:underline">Запросить новую ссылку</Link>
    </form>
  );
}

/** Confirms the address with the token from the email, once. */
export function VerifyEmail() {
  const token = useSearchParams().get("token") ?? "";
  const { user, refresh } = useAuth();
  const [state, setState] = useState<"working" | "done" | "failed">(token ? "working" : "failed");
  const [error, setError] = useState(token ? "" : "В ссылке нет кода. Откройте ссылку из письма целиком.");
  const started = useRef(false);

  useEffect(() => {
    if (!token || started.current) return;
    started.current = true; // the token is single-use: never post it twice
    api("/auth/verify", { method: "POST", json: { token } })
      .then(async () => {
        setState("done");
        await refresh();
      })
      .catch((err) => {
        setState("failed");
        setError(errText(err));
      });
  }, [token, refresh]);

  if (state === "working") return <Heading title="Подтверждаем почту…" text="Секунду." />;
  if (state === "done") {
    return (
      <div className="flex animate-rise flex-col gap-6">
        <CheckCircle2 className="size-10 text-success" aria-hidden />
        <Heading title="Почта подтверждена" text="Теперь документы можно скачивать в DOCX и PDF." />
        <Link href={user ? "/account" : "/login"} className="font-medium text-accent hover:underline">{user ? "В кабинет" : "Войти"}</Link>
      </div>
    );
  }
  return (
    <div className="flex animate-rise flex-col gap-6">
      <Heading title="Не получилось подтвердить" text="Ссылка могла устареть (она действует 24 часа) или уже использована." />
      <Alert text={error} />
      {user && !user.emailVerified ? <ResendButton /> : <Link href={user ? "/account" : "/login"} className="font-medium text-accent hover:underline">{user ? "В кабинет" : "Войти"}</Link>}
    </div>
  );
}

/** Sends the confirmation email again (limited on the server). */
export function ResendButton({ size = "lg" }: { size?: "sm" | "md" | "lg" }) {
  const [state, setState] = useState<"idle" | "busy" | "sent">("idle");
  const [error, setError] = useState("");
  const resend = async () => {
    setState("busy");
    setError("");
    try {
      await api("/auth/verify/resend", { method: "POST" });
      setState("sent");
    } catch (err) {
      setState("idle");
      setError(errText(err));
    }
  };
  return (
    <div className="flex flex-col gap-2">
      <Button size={size} variant="secondary" loading={state === "busy"} disabled={state === "sent"} onClick={resend}>
        {state === "sent" ? "Письмо отправлено" : "Отправить письмо ещё раз"}
      </Button>
      <p role="status" className="text-sm text-text-2">{state === "sent" ? "Проверьте почту, ссылка действует 24 часа." : ""}</p>
      {error && <p role="alert" className="text-sm text-danger">{error}</p>}
    </div>
  );
}
