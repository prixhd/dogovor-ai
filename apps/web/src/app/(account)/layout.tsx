import type { Metadata } from "next";
import { AccountShell } from "@/components/account/AccountShell";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Личный кабинет", robots: { index: false } };

export default function AccountLayout({ children }: { children: React.ReactNode }) {
  return <AccountShell>{children}</AccountShell>;
}
