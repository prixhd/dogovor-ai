import Link from "next/link";
import { Logo } from "@/components/layout/Logo";
import { ThemeToggle } from "@/components/layout/ThemeToggle";
import { HeroSheet } from "@/components/landing/HeroSheet";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export default function AuthLayout({ children }: { children: React.ReactNode }) {
  return (
    <div className="grid min-h-dvh lg:grid-cols-[1fr_1.05fr]">
      <div className="flex flex-col px-4 py-6 sm:px-10">
        <header className="flex items-center justify-between">
          <Logo />
          <ThemeToggle />
        </header>
        <main id="main" className="flex flex-1 items-center justify-center py-12">
          <div className="w-full max-w-[420px]">{children}</div>
        </main>
        <footer className="text-center text-xs text-text-2">
          <p>Входя через Яндекс, вы принимаете <Link href="/legal/terms" className="underline hover:text-text">пользовательское соглашение</Link> и <Link href="/legal/privacy" className="underline hover:text-text">политику обработки персональных данных</Link>. Документы видны только вам.</p>
        </footer>
      </div>
      <aside aria-hidden className="relative hidden overflow-hidden border-l border-line bg-surface-2 p-12 text-text lg:flex lg:flex-col lg:justify-between">
        <div className="pointer-events-none absolute -right-32 -top-32 size-[520px] rounded-full bg-accent/15 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-40 -left-20 size-[460px] rounded-full bg-ai/15 blur-3xl" />
        <blockquote className="relative max-w-md">
          <p className="font-display text-3xl font-bold leading-tight tracking-tight">«Документы перестали пугать: ответил на вопросы, подставил реквизиты, скачал.»</p>
          <footer className="mt-4 text-sm text-text-2">Так мы хотим, чтобы о нас говорили</footer>
        </blockquote>
        <div className="relative scale-[.85]"><HeroSheet /></div>
        {/* No template count here: a number written by hand goes stale (it said 6 with 16 in the catalog). */}
        <div className="relative flex gap-8 text-sm text-text">
          <span><b className="block font-display text-2xl text-text">~5 мин</b>на документ</span>
          <span><b className="block font-display text-2xl text-text">0 ₽</b>навсегда</span>
        </div>
      </aside>
    </div>
  );
}
