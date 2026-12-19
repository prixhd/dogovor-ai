"use client";

import { useState } from "react";
import { Button } from "@/components/ui/Button";
import { useCaptcha } from "@/components/ui/Captcha";
import { api } from "@/lib/api";

export function GuestErase() {
  const [step, setStep] = useState<"email" | "token" | "done">("email");
  const [value, setValue] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const confirming = step === "token";
  const captcha = useCaptcha(step === "email");
  if (step === "done") return <p role="status">Гостевые обращения удалены.</p>;
  return <form className="mt-2 grid gap-2 text-sm" onSubmit={async (event) => {
    event.preventDefault();
    if (busy || !value.trim()) return;
    setBusy(true);
    setError("");
    try {
      await api(confirming ? "/support/erase/confirm" : "/support/erase", {
        method: "POST", json: { [step]: value.trim(), captchaToken: confirming ? undefined : captcha.token || undefined },
      });
      setValue("");
      setStep(confirming ? "done" : "token");
    } catch (e) {
      if (!confirming) captcha.reset();
      setError(e instanceof Error ? e.message : "Попробуйте ещё раз.");
    } finally {
      setBusy(false);
    }
  }}>
    <p>Удалятся все обращения без входа с этой почты, включая открытые, и переписка на сайте. Отменить удаление нельзя.</p>
    {confirming && <p>На эту почту придёт код подтверждения.</p>}
    <label>{confirming ? "Код из письма" : "Почта гостя"}
      <input required disabled={busy} className="mt-1 w-full rounded-xl border border-line bg-surface p-2" value={value}
        type={confirming ? "text" : "email"} autoComplete={confirming ? "one-time-code" : "email"}
        onChange={e => setValue(e.target.value)} />
    </label>
    {!confirming && captcha.widget}
    {error && <p role="alert" className="text-danger">{error}</p>}
    <Button type="submit" variant={confirming ? "danger" : "secondary"} size="sm" loading={busy} disabled={!value.trim()}>
      {confirming ? "Удалить все гостевые обращения" : "Получить код"}
    </Button>
    {confirming && <button type="button" disabled={busy} onClick={() => { setStep("email"); setValue(""); setError(""); }}>Изменить почту или запросить код повторно</button>}
  </form>;
}
