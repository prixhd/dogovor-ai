import type { Metadata } from "next";
import { UiShowcase } from "./UiShowcase";

// Rendered per request: the strict CSP puts a fresh nonce on every script (lib/csp.ts).
export const dynamic = "force-dynamic";

export const metadata: Metadata = { title: "Дизайн-система", robots: { index: false } };

export default function UiPage() {
  return <UiShowcase />;
}
