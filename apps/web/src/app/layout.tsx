import type { Metadata, Viewport } from "next";
import { Inter, Manrope, PT_Serif } from "next/font/google";
import { headers } from "next/headers";
import "./globals.css";
import { themeScript } from "@/components/layout/ThemeToggle";
import { CookieNotice } from "@/components/layout/CookieNotice";
import { ErrorReporter } from "@/components/layout/ErrorReporter";
import { ToastProvider } from "@/components/ui/Toast";
import { AuthProvider } from "@/lib/auth";
import { SHARE_IMAGE } from "@/lib/seo";

const inter = Inter({ variable: "--font-inter", subsets: ["latin", "cyrillic"], display: "swap" });
const manrope = Manrope({ variable: "--font-manrope", subsets: ["latin", "cyrillic"], display: "swap" });
const ptSerif = PT_Serif({ variable: "--font-pt-serif", subsets: ["latin", "cyrillic"], weight: ["400", "700"], display: "swap" });

export const metadata: Metadata = {
  metadataBase: new URL(process.env.APP_URL ?? "http://localhost:3000"),
  title: { default: "договор.ai: юридические документы по российскому праву", template: "%s · договор.ai" },
  description: "Конструктор договоров по российскому праву: анкета, заполнение по карточкам сторон и ИИ-помощник. Скачать DOCX бесплатно.",
  openGraph: { type: "website", locale: "ru_RU", siteName: "договор.ai", images: [SHARE_IMAGE] },
  twitter: { card: "summary_large_image" },
};

export const viewport: Viewport = {
  themeColor: [
    { media: "(prefers-color-scheme: light)", color: "#F6F3EC" },
    { media: "(prefers-color-scheme: dark)", color: "#0E0F12" },
  ],
};

export default async function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  // Per-request CSP nonce from middleware.ts (this makes every page dynamic).
  const nonce = (await headers()).get("x-nonce") ?? undefined;
  return (
    <html lang="ru" data-theme="light" data-scroll-behavior="smooth" suppressHydrationWarning>
      <head>
        <script nonce={nonce} suppressHydrationWarning dangerouslySetInnerHTML={{ __html: themeScript }} />
      </head>
      <body className={`${inter.variable} ${manrope.variable} ${ptSerif.variable} min-h-dvh antialiased`}>
        <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[200] focus:rounded-full focus:bg-surface focus:px-4 focus:py-2">
          Перейти к содержимому
        </a>
        <AuthProvider>
          <ToastProvider>{children}</ToastProvider>
          <CookieNotice />
          <ErrorReporter />
        </AuthProvider>
      </body>
    </html>
  );
}
