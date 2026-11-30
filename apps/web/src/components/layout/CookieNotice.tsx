"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { Button } from "@/components/ui/Button";
import { cookieNoticeSeen, markCookieNoticeSeen } from "@/lib/cookieNotice";

/** Tells that only necessary cookies are used; shown until dismissed. */
export function CookieNotice() {
  const [show, setShow] = useState(false);
  useEffect(() => setShow(!cookieNoticeSeen()), []);
  if (!show) return null;
  return (
    <div role="region" aria-label="Уведомление о cookie" className="fixed inset-x-3 bottom-3 z-40 mx-auto flex max-w-2xl flex-col gap-3 rounded-2xl border border-line bg-surface p-4 shadow-soft sm:flex-row sm:items-center">
      <p className="flex-1 text-sm text-text-2">
        Мы используем только необходимые cookie: чтобы вы оставались в аккаунте, для защиты форм и для учёта бесплатных вопросов ИИ без входа. Аналитики и рекламы нет. <Link href="/legal/privacy" className="underline hover:text-text">Подробнее</Link>
      </p>
      <Button size="sm" onClick={() => { markCookieNoticeSeen(); setShow(false); }}>Понятно</Button>
    </div>
  );
}
