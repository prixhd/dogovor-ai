"use client";

import Link from "next/link";
import { useEffect, useRef, useState } from "react";
import { Button } from "@/components/ui/Button";
import { cookieNoticeSeen, markCookieNoticeSeen } from "@/lib/cookieNotice";

// noticeVar holds the height the notice takes at the bottom of the screen
// (with its gap): the help button and widget stand above it, so they never
// cover «Понятно».
const noticeVar = "--cookie-notice-h";

/** Tells that only necessary cookies are used; shown until dismissed. */
export function CookieNotice() {
  const [show, setShow] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  useEffect(() => setShow(!cookieNoticeSeen()), []);
  useEffect(() => {
    const el = box.current;
    const root = document.documentElement.style;
    if (!show || !el) return;
    const put = () => root.setProperty(noticeVar, `${el.offsetHeight + 12}px`);
    // On a phone the help button hides while the notice is up (globals:
    // SupportProvider reads this attribute): two floating things cover the page.
    document.documentElement.setAttribute("data-cookie-notice", "");
    put();
    const ro = typeof ResizeObserver === "undefined" ? null : new ResizeObserver(put);
    ro?.observe(el);
    return () => {
      ro?.disconnect();
      root.removeProperty(noticeVar);
      document.documentElement.removeAttribute("data-cookie-notice");
    };
  }, [show]);
  if (!show) return null;
  return (
    <div ref={box} role="region" aria-label="Уведомление о cookie" className="fixed inset-x-3 bottom-3 z-40 mx-auto flex max-w-2xl items-center gap-3 rounded-2xl border border-line bg-surface p-3 shadow-soft sm:p-4 print:hidden">
      <p className="flex-1 text-sm text-text-2">
        {/* A phone gets one short line instead of a quarter of the screen. */}
        <span className="sm:hidden">Только необходимые cookie, без аналитики и рекламы.</span>
        <span className="max-sm:hidden">Мы используем только необходимые cookie: чтобы вы оставались в аккаунте, для защиты форм и для учёта бесплатных вопросов ИИ без входа. Аналитики и рекламы нет.</span>{" "}
        <Link href="/legal/privacy" className="underline hover:text-text">Подробнее</Link>
      </p>
      <Button size="sm" onClick={() => { markCookieNoticeSeen(); setShow(false); }}>Понятно</Button>
    </div>
  );
}
