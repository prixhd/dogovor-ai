"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { ChevronDown, Menu, X } from "lucide-react";
import { type FocusEvent, useCallback, useEffect, useId, useRef, useState } from "react";
import { Logo } from "./Logo";
import { ThemeToggle } from "./ThemeToggle";
import { LinkButton } from "@/components/ui/Button";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/cn";
import { headerNav, isActiveSection, type Section } from "@/lib/sections";
import { useDismiss } from "@/lib/useDismiss";

// The row is capped at 1240px, so these sizes hold at every desktop width;
// with the lawyer's sections it is full at 1280px (e2e home.spec, «fits»).
const linkClass = "whitespace-nowrap rounded-full px-1.5 py-2 text-sm font-medium text-text-2 transition-colors hover:text-text";

/** «Ещё»: the sections that don't fit the row (calculator, articles, contacts). */
function MoreMenu({ items, path }: { items: Section[]; path: string }) {
  const [open, setOpen] = useState(false);
  const box = useRef<HTMLDivElement>(null);
  const button = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => setOpen(false), []);
  useDismiss(open, box, close, button);
  useEffect(close, [path, close]);
  const menuId = useId();
  const active = items.some((n) => isActiveSection(n.href, path));
  // Tab past the last item (or Shift+Tab past the button) leaves the menu:
  // close it. Focus going nowhere (Safari blurs on a click without focusing
  // the link) is left to useDismiss, or the link would vanish mid-click.
  const onBlur = (e: FocusEvent<HTMLDivElement>) => {
    const to = e.relatedTarget as Node | null;
    if (to && !box.current?.contains(to)) close();
  };
  return (
    <div ref={box} className="relative" onBlur={onBlur}>
      <button ref={button} type="button" className={cn(linkClass, "inline-flex items-center gap-1", active && "text-accent-text")} aria-expanded={open} aria-controls={open ? menuId : undefined} data-active={active} onClick={() => setOpen(!open)}>
        Ещё<ChevronDown className={cn("size-4 transition-transform", open && "rotate-180")} aria-hidden />
      </button>
      {open && (
        <div id={menuId} className="absolute right-0 top-full mt-2 flex min-w-44 flex-col rounded-2xl border border-line bg-surface p-1.5 shadow-lg">
          {items.map((n) => (
            <Link key={n.href} href={n.href} onClick={close} className={cn("rounded-xl px-3 py-2 text-ui font-medium text-text-2 hover:bg-surface-2 hover:text-text", isActiveSection(n.href, path) && "text-accent-text")}>
              {n.label}
            </Link>
          ))}
        </div>
      )}
    </div>
  );
}

/** Site header; `lawyer`, `articles` and `contacts` add those pages when they are on. */
export function Header({ articles = false, contacts = false, lawyer = false }: { articles?: boolean; contacts?: boolean; lawyer?: boolean }) {
  const { main, more } = headerNav({ articles, contacts, lawyer });
  const path = usePathname();
  const { user, loading } = useAuth();
  const [open, setOpen] = useState(false);
  const header = useRef<HTMLElement>(null);
  const toggle = useRef<HTMLButtonElement>(null);
  const close = useCallback(() => setOpen(false), []);
  useDismiss(open, header, close, toggle);
  // A new page closes the menu (back/forward included, not only menu links).
  useEffect(close, [path, close]);
  return (
    <header ref={header} className="sticky top-0 z-40 h-16 border-b border-line/70 bg-bg/80 backdrop-blur-xl">
      <div className="mx-auto flex h-full max-w-[1240px] items-center justify-between gap-2 px-4 sm:px-6">
        <Logo />
        <nav className="hidden items-center xl:flex" aria-label="Главное меню">
          {main.map((n) => (
            <Link key={n.href} href={n.href} className={cn(linkClass, isActiveSection(n.href, path) && "text-accent-text")}>
              {n.label}
            </Link>
          ))}
          <MoreMenu items={more} path={path} />
        </nav>
        <div className="flex items-center gap-1.5">
          <ThemeToggle />
          {!loading && (user ? (
            <LinkButton href="/account" variant="secondary" size="sm" className="max-sm:hidden">
              <span className="grid size-6 place-items-center rounded-full bg-accent text-2xs font-bold text-accent-ink">{(user.name || user.email)[0]?.toUpperCase()}</span>
              Кабинет
            </LinkButton>
          ) : (
            <>
              <Link href="/login" className="hidden px-3 text-ui font-medium text-text-2 hover:text-text sm:block">Войти</Link>
            </>
          ))}
          <button ref={toggle} className="grid size-10 place-items-center rounded-full hover:bg-surface-2 xl:hidden" onClick={() => setOpen(!open)} aria-label="Меню" aria-expanded={open}>
            {open ? <X className="size-5" /> : <Menu className="size-5" />}
          </button>
        </div>
      </div>
      {open && (
        <div className="border-b border-line bg-bg px-4 pb-4 xl:hidden">
          <nav className="flex flex-col" aria-label="Мобильное меню">
            {[...main, ...more].map((n) => (
              <Link key={n.href} href={n.href} onClick={() => setOpen(false)} className="border-b border-line py-3 text-base font-medium">{n.label}</Link>
            ))}
            <Link href={user ? "/account" : "/login"} onClick={() => setOpen(false)} className="py-3 text-base font-medium text-accent-text">
              {user ? "Личный кабинет" : "Войти"}
            </Link>
          </nav>
        </div>
      )}
    </header>
  );
}
