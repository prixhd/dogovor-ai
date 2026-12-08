import { api } from "./api";

/** Yandex SmartCaptcha's widget script (its host is allowed in the CSP). */
export const captchaScript = "https://smartcaptcha.yandexcloud.net/captcha.js";

/** The public key from GET /captcha/config; "" means the captcha is off. */
export function parseCaptchaConfig(v: unknown): string {
  if (!v || typeof v !== "object") return "";
  const key = (v as Record<string, unknown>).siteKey;
  return typeof key === "string" && /^[\w-]{1,200}$/.test(key) ? key : "";
}

let keyPromise: Promise<string> | null = null;

/** Asked once per page load; a failed request means no captcha (the server
 *  then answers «подтвердите, что вы не робот» and the form shows it). */
export function captchaKey(): Promise<string> {
  keyPromise ??= api<unknown>("/captcha/config").then(parseCaptchaConfig, () => {
    keyPromise = null;
    return "";
  });
  return keyPromise;
}

type SmartCaptcha = {
  render(el: HTMLElement, opts: { sitekey: string; hl: string; callback: (token: string) => void }): number;
  reset(id?: number): void;
  destroy(id?: number): void;
};

declare global {
  interface Window {
    smartCaptcha?: SmartCaptcha;
  }
}

let scriptPromise: Promise<SmartCaptcha> | null = null;

/** Loads the widget script once. */
export function loadCaptcha(): Promise<SmartCaptcha> {
  scriptPromise ??= new Promise<SmartCaptcha>((resolve, reject) => {
    if (window.smartCaptcha) return resolve(window.smartCaptcha);
    const s = document.createElement("script");
    s.src = captchaScript;
    s.async = true;
    s.onload = () => (window.smartCaptcha ? resolve(window.smartCaptcha) : reject(new Error("captcha")));
    s.onerror = () => {
      scriptPromise = null;
      s.remove();
      reject(new Error("captcha"));
    };
    document.head.appendChild(s);
  });
  return scriptPromise;
}
