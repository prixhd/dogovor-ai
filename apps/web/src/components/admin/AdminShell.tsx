"use client";

import Link from "next/link";
import { usePathname } from "next/navigation";
import { useCallback, useEffect, useState } from "react";
import { ArrowLeft, BarChart3, FileText, Newspaper, PanelLeft, ScrollText, Users, X, Percent, Scale, Landmark } from "lucide-react";
import { Logo } from "@/components/layout/Logo";
import { NotFoundView } from "@/components/layout/NotFoundView";
import { ThemeToggle } from "@/components/layout/ThemeToggle";
import { Skeleton } from "@/components/ui/Card";
import { Drawer } from "@/components/ui/Drawer";
import { MfaGate } from "@/components/admin/MfaGate";
import { api, ApiError } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { MFA_REQUIRED_EVENT, type MfaStatus } from "@/lib/mfa";
import { cn } from "@/lib/cn";
import { canSee, isStaff, readySections, roleLabels, sectionPaths, type AdminSection } from "@/lib/roles";

const nav: { label: string; icon: typeof Users; section: AdminSection }[] = [
  { label: "Обзор", icon: BarChart3, section: "overview" },
  { label: "Пользователи", icon: Users, section: "users" },
  { label: "Журнал", icon: ScrollText, section: "audit" },
  { label: "Шаблоны", icon: FileText, section: "templates" },
  { label: "Обращения", icon: Scale, section: "requests" },
  { label: "Ключевые ставки", icon: Percent, section: "rates" },
  { label: "Реквизиты пошлины", icon: Landmark, section: "requisites" },
  { label: "Статьи", icon: Newspaper, section: "articles" },
];

/** Admin layout: same visual language as the cabinet, guarded by role. */
export function AdminShell({ children }: { children: React.ReactNode }) {
  const { user, loading } = useAuth();
  const path = usePathname();
  const [open, setOpen] = useState(false);
  const closeMenu = useCallback(() => setOpen(false), []);
  useEffect(() => setOpen(false), [path]);
  const staff = !!user && isStaff(user.role);
  // Second-factor state for the signed-in staff member. `unlocked` remembers
  // that the pages were already shown: when the 12-hour confirmation runs out
  // mid-work, the code screen covers the page instead of unmounting it, so
  // unsaved edits survive.
  const [mfa, setMfa] = useState<{ userId: string; status: MfaStatus } | null>(null);
  const [mfaState, setMfaState] = useState<"ok" | "notfound" | "error">("ok");
  const [unlocked, setUnlocked] = useState(false);
  const userId = user?.id ?? "";

  const refresh = useCallback(async () => {
    try {
      const status = await api<MfaStatus>("/auth/mfa");
      setMfa({ userId, status });
      setMfaState("ok");
    } catch (e) {
      setMfaState(e instanceof ApiError && e.status === 404 ? "notfound" : "error");
    }
  }, [userId]);

  useEffect(() => {
    setUnlocked(false);
    setMfaState("ok");
    if (!staff) return;
    refresh();
    // An admin call can also learn that the confirmation expired.
    const onRequired = (e: Event) => {
      const enrolled = !!(e as CustomEvent<{ enrolled: boolean }>).detail?.enrolled;
      setMfa((m) => ({ userId, status: { enrolled, verified: false, backupLeft: m?.status.backupLeft ?? 0 } }));
    };
    window.addEventListener(MFA_REQUIRED_EVENT, onRequired);
    return () => window.removeEventListener(MFA_REQUIRED_EVENT, onRequired);
  }, [staff, userId, refresh]);

  // State left over from another account is never used.
  const status = mfa?.userId === userId ? mfa.status : null;
  useEffect(() => {
    if (status?.verified) setUnlocked(true);
  }, [status?.verified]);

  if (loading || (staff && !status && mfaState === "ok")) {
    return <div className="flex flex-col gap-4 p-8"><Skeleton className="h-8 w-60" /><Skeleton className="h-40" /><Skeleton className="h-64" /></div>;
  }
  if (!user || !isStaff(user.role) || mfaState === "notfound") return <NotFoundView main />;
  if (mfaState === "error") {
    return <p role="alert" className="p-8 text-text-2">Не удалось проверить двухфакторный вход. Обновите страницу.</p>;
  }
  const gate = status && !status.verified && (
    <MfaGate
      enrolled={status.enrolled}
      email={user.email}
      overlay={unlocked}
      onDone={() => setMfa({ userId, status: { ...status, enrolled: true, verified: true } })}
      onStale={refresh}
    />
  );
  if (gate && !unlocked) return gate;

  const items = nav
    .filter((n) => readySections.includes(n.section) && canSee(user.role, n.section))
    .map((n) => ({ ...n, href: sectionPaths[n.section] }));
  const sidebar = (
    <div className="flex h-full flex-col gap-8 p-5">
      <div className="flex items-center justify-between">
        <Logo />
        <button className="grid size-9 place-items-center rounded-full hover:bg-surface-2 lg:hidden" onClick={() => setOpen(false)} aria-label="Закрыть меню"><X className="size-5" /></button>
      </div>
      <div className="rounded-2xl bg-ink-block px-4 py-3 text-on-ink">
        <p className="text-xs text-on-ink/60">Админка</p>
        <p className="font-display font-bold">{roleLabels[user.role]}</p>
      </div>
      <nav aria-label="Админка" className="flex flex-col gap-1">
        {items.map((n) => {
          const active = n.href === "/admin" ? path === "/admin" : path.startsWith(n.href);
          return (
            <Link key={n.href} href={n.href} aria-current={active ? "page" : undefined} className={cn("flex items-center gap-3 rounded-xl px-3 py-2.5 text-ui transition-colors", active ? "bg-surface font-semibold shadow-soft" : "text-text-2 hover:bg-surface/60 hover:text-text")}>
              <n.icon className="size-[18px]" />
              {n.label}
            </Link>
          );
        })}
        {items.length === 0 && <p className="px-3 text-sm text-text-2">Разделы для вашей роли появятся скоро.</p>}
      </nav>
      <div className="mt-auto flex items-center justify-between">
        <Link href="/account" className="flex items-center gap-2 rounded-full px-3 py-2 text-sm text-text-2 hover:bg-surface hover:text-text"><ArrowLeft className="size-4" />В кабинет</Link>
        <ThemeToggle />
      </div>
    </div>
  );

  return (
    <div className="min-h-dvh bg-[color-mix(in_srgb,var(--surface-2)_70%,var(--bg))] lg:p-3">
      <aside className="fixed inset-y-3 left-3 hidden w-[272px] rounded-3xl bg-[color-mix(in_srgb,var(--surface-2)_60%,transparent)] lg:block">{sidebar}</aside>
      <Drawer open={open} onClose={closeMenu} label="Меню админки" className="lg:hidden">{sidebar}</Drawer>
      <div className="flex min-h-dvh flex-col bg-surface lg:ml-[284px] lg:min-h-[calc(100dvh-24px)] lg:rounded-3xl lg:border lg:border-line lg:shadow-soft">
        <div className="flex h-16 items-center gap-3 border-b border-line px-4 lg:hidden">
          <button onClick={(e) => {
            // Touch taps in Safari do not focus buttons. Give the native
            // dialog an explicit return target before opening the menu.
            e.currentTarget.focus();
            setOpen(true);
          }} className="grid size-10 place-items-center rounded-full hover:bg-surface-2" aria-label="Открыть меню"><PanelLeft className="size-5" /></button>
          <Logo />
        </div>
        <main id="main" className="min-w-0 flex-1" inert={!!gate || undefined}>{children}</main>
      </div>
      {gate}
    </div>
  );
}

/** Guard for a single admin page: renders 404 when the role lacks the section. */
export function SectionGuard({ section, children }: { section: AdminSection; children: React.ReactNode }) {
  const { user } = useAuth();
  if (!user || !canSee(user.role, section) || !readySections.includes(section)) return <NotFoundView />;
  return <>{children}</>;
}
