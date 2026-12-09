"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Menu, X } from "lucide-react";
import { type FocusEvent, useCallback, useEffect, useId, useRef, useState } from "react";
import { Logo } from "./Logo";
import { ThemeToggle } from "./ThemeToggle";
import { LinkButton } from "@/components/ui/Button";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/cn";
import { headerNav, isActiveSection } from "@/lib/sections";
import { useDismiss } from "@/lib/useDismiss";

/**
 * Site header. Owner, 05.12 (until the client approves a header layout):
 * every section sits behind the hamburger at all widths; the row keeps the
 * logo, the theme toggle and the sign-in. `lawyer`, `articles` and `contacts`
 * add those pages when they are on.
 */
export function Header({ articles = false, contacts = false, lawyer = false }: { articles?: boolean; contacts?: boolean; lawyer?: boolean }) {
  const { main, more } = headerNav({ articles, contacts, lawyer });
  const path = usePathname();
  const { user, loading } = useAuth();
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => setOpen(false), []);
  const menuId = useId();
  useDismiss(open, box, close, toggle);
  // A new page closes the menu (back/forward included, not only menu links).
  useEffect(close, [path, close]);
  // Tab past the last link (or Shift+Tab past the button) leaves the menu:
  // close it. Focus going nowhere (Safari blurs on a click without focusing
  // the link) is left to useDismiss, or the link would vanish mid-click.
  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    const to = e.relatedTarget as Node | null;
    if (to && !box.current?.contains(to)) close();
  };
  return (
    <header className="sticky top-0 z-40 h-16 border-b border-line/70 bg-bg/80 backdrop-blur-xl print:hidden">
      <div className="relative mx-auto flex h-full max-w-[1240px] items-center justify-between gap-2 px-4 sm:px-6">
        <Logo />
        <div className="flex items-center gap-1.5">
          <ThemeToggle />
          {!loading && (user ? (
            <LinkButton href="/account" variant="secondary" size="sm" className="max-sm:hidden">
              <span className="grid size-6 place-items-center rounded-full bg-accent text-2xs font-bold text-accent-ink">{(user.name || user.email)[0]?.toUpperCase()}</span>
              Кабинет
            </LinkButton>
          ) : (
            <Link href="/login" className="hidden px-3 text-ui font-medium text-text-2 hover:text-text sm:block">Войти</Link>
          ))}
          <div ref={box} onBlur={onBlur}>
            <button ref={toggle} type="button" className="grid size-11 place-items-center rounded-full hover:bg-surface-2" onClick={() => setOpen(!open)} aria-label="Меню" aria-expanded={open} aria-controls={open ? menuId : undefined}>
              {open ? <X className="size-5" aria-hidden /> : <Menu className="size-5" aria-hidden />}
            </button>
            {open && (
              <nav id={menuId} aria-label="Главное меню" className="absolute inset-x-4 top-full mt-2 flex flex-col rounded-2xl border border-line bg-surface p-2 shadow-lift sm:left-auto sm:right-6 sm:w-80">
                {[...main, ...more].map((n) => (
                  <Link key={n.href} href={n.href} onClick={close} className={cn("rounded-xl px-4 py-3 text-base font-medium text-text-2 hover:bg-surface-2 hover:text-text", isActiveSection(n.href, path) && "text-accent-text")}>
                    {n.label}
                  </Link>
                ))}
                <div className="mt-1 border-t border-line pt-1">
                  <Link href={user ? "/account" : "/login"} onClick={close} className="block rounded-xl px-4 py-3 text-base font-medium text-accent-text hover:bg-surface-2">
                    {user ? "Личный кабинет" : "Войти"}
                  </Link>
                </div>
              </nav>
            )}
          </div>
        </div>
      </div>
    </header>
  );
}
