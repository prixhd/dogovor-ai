"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { captchaKey, loadCaptcha } from "@/lib/captcha";

/** Shown when the captcha is on but its script did not load (often a blocker). */
export const captchaBlockedText = "Не загрузилась проверка «я не робот». Отключите блокировщик рекламы для этого сайта и обновите страницу.";

/**
 * Yandex SmartCaptcha for a form (owner, 08.12). Renders nothing while the
 * captcha is off (no keys on the server). The form sends `token` as
 * captchaToken and calls `reset` after a failed submit: a token is single-use,
 * and a config request that failed is asked again.
 * `enabled` false (a sign-in form, a signed-in visitor) loads nothing.
 */
export function useCaptcha(enabled = true): { widget: React.ReactNode; token: string; reset: () => void } {
  // A callback ref: the form step can unmount and mount the box again.
  const [box, setBox] = useState<HTMLDivElement | null>(null);
  const id = useRef<number | undefined>(undefined);
  const [key, setKey] = useState("");
  const [token, setToken] = useState("");
  const [blocked, setBlocked] = useState(false);
  const [attempt, setAttempt] = useState(0);

  useEffect(() => {
    if (!enabled) return;
    let alive = true;
    void captchaKey().then((k) => alive && setKey(k));
    return () => {
      alive = false;
    };
  }, [enabled, attempt]);

  // Runs after the box is shown, so the widget measures a visible element.
  useEffect(() => {
    if (!key || !box) return;
    let alive = true;
    setBlocked(false);
    loadCaptcha().then(
      (sc) => {
        if (alive) id.current = sc.render(box, { sitekey: key, hl: "ru", callback: (t) => setToken(t) });
      },
      () => alive && setBlocked(true),
    );
    return () => {
      alive = false;
      if (id.current !== undefined) window.smartCaptcha?.destroy(id.current);
      id.current = undefined;
      setToken("");
    };
  }, [key, box, attempt]);

  const reset = useCallback(() => {
    setToken("");
    if (id.current !== undefined) window.smartCaptcha?.reset(id.current);
    // No widget (the config request failed or the script was blocked): try
    // both again.
    else setAttempt((n) => n + 1);
  }, []);

  const widget = (
    <>
      <div ref={setBox} className={key && !blocked ? "min-h-[102px]" : "hidden"} data-testid="captcha" />
      {key && blocked && <p role="alert" className="rounded-xl bg-tag-coral px-4 py-3 text-sm text-tag-coral-fg">{captchaBlockedText}</p>}
    </>
  );
  return { widget, token, reset };
}
