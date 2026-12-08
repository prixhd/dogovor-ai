"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { captchaKey, loadCaptcha } from "@/lib/captcha";

/**
 * Yandex SmartCaptcha for a form (owner, 08.12). Renders nothing while the
 * captcha is off (no keys on the server). The form sends `token` as
 * captchaToken and calls `reset` after a failed submit: a token is single-use.
 * `enabled` false (a sign-in form, a signed-in visitor) loads nothing.
 */
export function useCaptcha(enabled = true): { widget: React.ReactNode; token: string; reset: () => void } {
  // A callback ref: the form step can unmount and mount the box again.
  const [box, setBox] = useState<HTMLDivElement | null>(null);
  const id = useRef<number | undefined>(undefined);
  const [key, setKey] = useState("");
  const [token, setToken] = useState("");

  useEffect(() => {
    if (!enabled) return;
    let alive = true;
    void captchaKey().then((k) => alive && setKey(k));
    return () => {
      alive = false;
    };
  }, [enabled]);

  // Runs after the box is shown, so the widget measures a visible element.
  useEffect(() => {
    if (!key || !box) return;
    let alive = true;
    loadCaptcha().then(
      (sc) => {
        if (alive) id.current = sc.render(box, { sitekey: key, hl: "ru", callback: (t) => setToken(t) });
      },
      () => {}, // the script did not load: the server's answer tells the visitor
    );
    return () => {
      alive = false;
      if (id.current !== undefined) window.smartCaptcha?.destroy(id.current);
      id.current = undefined;
      setToken("");
    };
  }, [key, box]);

  const reset = useCallback(() => {
    setToken("");
    if (id.current !== undefined) window.smartCaptcha?.reset(id.current);
  }, []);

  const widget = <div ref={setBox} className={key ? "min-h-[102px]" : "hidden"} data-testid="captcha" />;
  return { widget, token, reset };
}
