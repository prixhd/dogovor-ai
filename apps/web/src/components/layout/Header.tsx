"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { Menu, X } from "lucide-react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Logo } from "./Logo";
import { ThemeToggle } from "./ThemeToggle";
import { LinkButton } from "@/components/ui/Button";
import { useAuth } from "@/lib/auth";
import { cn } from "@/lib/cn";
import { headerNav, isActiveSection } from "@/lib/sections";
import { useDismiss } from "@/lib/useDismiss";

/** Site header; `articles` and `contacts` add those pages when they are on. */
export function Header({ articles = false, contacts = false }: { articles?: boolean; contacts?: boolean }) {
  const nav = headerNav({ articles, contacts });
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
      <div className="mx-auto flex h-full max-w-[1240px] items-center justify-between gap-4 px-4 sm:px-6">
        <Logo />
        <nav className="hidden items-center gap-1 xl:flex" aria-label="Главное меню">
          {nav.map((n) => (
            <Link key={n.href} href={n.href} className={cn("whitespace-nowrap rounded-full px-2.5 py-2 text-ui font-medium text-text-2 transition-colors hover:text-text", isActiveSection(n.href, path) && "text-accent-text")}>
              {n.label}
            </Link>
          ))}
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
            {nav.map((n) => (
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
