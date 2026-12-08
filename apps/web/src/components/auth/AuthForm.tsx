"use client";

import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { useState } from "react";
import { Button } from "@/components/ui/Button";
import { useCaptcha } from "@/components/ui/Captcha";
import { Checkbox, Input } from "@/components/ui/Field";
import { PasswordInput } from "@/components/ui/PasswordInput";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { nameError, passwordError } from "@/lib/credentials";

const oauthErrors: Record<string, string> = {
  yandex_not_configured: "Вход через Яндекс пока не подключён. Войдите по почте и паролю.",
  yandex_failed: "Не удалось войти через Яндекс. Попробуйте ещё раз или войдите по почте.",
  blocked: "Аккаунт заблокирован. Напишите в поддержку",
};

/** Only a path on this site: browsers read «/\\host» like «//host». */
export function safeNext(p: string | null) {
  return p && p.startsWith("/") && !p.startsWith("//") && !p.includes("\\") ? p : "/account";
}

/** Where the confirmation link returns to after sign-up (same browser). */
export const AFTER_VERIFY_KEY = "after-verify";

export function AuthForm({ mode }: { mode: "login" | "register" }) {
  const params = useSearchParams();
  const router = useRouter();
  const { refresh } = useAuth();
  const next = safeNext(params.get("next"));
  const [form, setForm] = useState({ email: "", password: "", name: "" });
  const [consent, setConsent] = useState(false);
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [message, setMessage] = useState(oauthErrors[params.get("error") ?? ""] ?? "");
  const [busy, setBusy] = useState(false);
  // Sign-up answers «check your email» for a new and a taken address alike
  // and starts no session (09.12): the link in the email signs in.
  const [sentTo, setSentTo] = useState("");
  // Sign-in asks for the captcha only after failures on the address (09.12).
  const [needCaptcha, setNeedCaptcha] = useState(false);
  const captcha = useCaptcha(mode === "register" || needCaptcha); // off without server keys

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (busy) return;
    // Sign-up rules the server checks too: no request for a value it refuses.
    // Login checks nothing here: the server answers only «wrong password».
    if (mode === "register") {
      const local: Record<string, string> = {};
      const pw = passwordError(form.password);
      const nm = nameError(form.name);
      if (pw) local.password = pw;
      if (nm) local.name = nm;
      if (Object.keys(local).length) {
        setErrors(local);
        setMessage("Проверьте поля формы");
        return;
      }
    }
    setBusy(true);
    setErrors({});
    setMessage("");
    try {
      await api(`/auth/${mode}`, { method: "POST", json: mode === "login" ? { email: form.email, password: form.password, captchaToken: needCaptcha ? captcha.token || undefined : undefined } : { ...form, consent, captchaToken: captcha.token || undefined } });
      if (mode === "register") {
        try {
          localStorage.setItem(AFTER_VERIFY_KEY, next);
        } catch {
          /* storage blocked: the link leads to the cabinet */
        }
        setSentTo(form.email.trim());
        return;
      }
      await refresh();
      router.push(next);
    } catch (err) {
      if (mode === "register" || needCaptcha) captcha.reset();
      if (mode === "login" && err instanceof ApiError && (err.code === "captcha_required" || err.code === "captcha_failed")) setNeedCaptcha(true);
      if (err instanceof ApiError) {
        setMessage(err.message);
      } else setMessage("Сеть недоступна. Попробуйте ещё раз.");
      try {
        const body = (err as { fields?: Record<string, string> }).fields;
        if (body) setErrors(body);
      } catch {
        /* ignore */
      }
    } finally {
      setBusy(false);
    }
  };

  const isLogin = mode === "login";
  if (sentTo) {
    return (
      <div className="flex flex-col gap-6" role="status">
        <h1 className="font-display text-3xl font-extrabold tracking-tight sm:text-4xl">Проверьте почту</h1>
        <p className="text-text-2">
          Мы отправили письмо на <span className="font-medium text-text">{sentTo}</span>. Откройте ссылку из письма, чтобы подтвердить адрес и войти. Ссылка действует 24 часа.
        </p>
        <p className="text-sm text-text-2">Письма нет? Проверьте папку «Спам». Если аккаунт с этой почтой уже был, в письме будет ссылка для входа.</p>
        <Link href={`/login${params.get("next") ? `?next=${encodeURIComponent(next)}` : ""}`} className="font-medium text-accent-text hover:underline">Войти с паролем</Link>
      </div>
    );
  }
  return (
    <div className="flex flex-col gap-7">
      <div>
        <h1 className="font-display text-3xl font-extrabold tracking-tight sm:text-4xl">{isLogin ? "С возвращением" : "Создайте аккаунт"}</h1>
        <p className="mt-2 text-text-2">{isLogin ? "Войдите, чтобы скачивать и хранить документы." : "Бесплатно. Документы и карточки сторон будут в вашем кабинете."}</p>
      </div>
      <a
        href={`/api/auth/yandex/start?next=${encodeURIComponent(next)}`}
        className="flex h-12 items-center justify-center gap-3 rounded-full border border-line bg-surface font-medium transition-colors hover:bg-surface-2"
      >
        <span className="grid size-6 place-items-center rounded-full bg-[#fc3f1d] text-sm font-bold text-white">Я</span>
        Войти через Яндекс ID
      </a>
      <div className="flex items-center gap-4 text-sm text-text-2"><span className="h-px flex-1 bg-line" />или по почте<span className="h-px flex-1 bg-line" /></div>
      <form onSubmit={submit} className="flex flex-col gap-4" noValidate>
        {!isLogin && <Input label="Имя" autoComplete="name" value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} error={errors.name} placeholder="Как к вам обращаться" />}
        <Input label="Почта" type="email" autoComplete="email" spellCheck={false} required value={form.email} onChange={(e) => setForm({ ...form, email: e.target.value })} error={errors.email} placeholder="you@example.ru" />
        <PasswordInput
          label="Пароль"
          autoComplete={isLogin ? "current-password" : "new-password"}
          required
          value={form.password}
          onChange={(e) => setForm({ ...form, password: e.target.value })}
          error={errors.password}
          hint={isLogin ? undefined : "Не короче 8 символов"}
        />
        {isLogin && (
          <Link href="/forgot" className="-mt-2 self-end text-sm text-text-2 hover:text-text hover:underline">Забыли пароль?</Link>
        )}
        {!isLogin && (
          <div className="flex flex-col gap-1">
            <label className="flex items-start gap-3 text-sm leading-snug">
              <Checkbox className="mt-0.5 shrink-0" checked={consent} onChange={(e) => setConsent(e.target.checked)} aria-invalid={!!errors.consent || undefined} aria-describedby={errors.consent ? "consent-error" : undefined} />
              <span>
                Принимаю <Link href="/legal/terms" target="_blank" className="text-accent-text hover:underline">пользовательское соглашение</Link> и даю согласие на обработку персональных данных по <Link href="/legal/privacy" target="_blank" className="text-accent-text hover:underline">политике</Link>
              </span>
            </label>
            {errors.consent && <p id="consent-error" className="text-caption text-danger">{errors.consent}</p>}
          </div>
        )}
        {(!isLogin || needCaptcha) && captcha.widget}
        {message && <p role="alert" className="rounded-xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">{message}</p>}
        <Button type="submit" size="lg" loading={busy} className="mt-1">{isLogin ? "Войти" : "Зарегистрироваться"}</Button>
      </form>
      <p className="text-center text-sm text-text-2">
        {isLogin ? "Нет аккаунта? " : "Уже есть аккаунт? "}
        <Link href={`/${isLogin ? "register" : "login"}${params.get("next") ? `?next=${encodeURIComponent(next)}` : ""}`} className="font-medium text-accent-text hover:underline">
          {isLogin ? "Зарегистрироваться" : "Войти"}
        </Link>
      </p>
    </div>
  );
}
