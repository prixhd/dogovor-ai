"use client";

import { createContext, useCallback, useContext, useMemo, useRef, useState } from "react";
import { LifeBuoy } from "lucide-react";
import type { Contact } from "@/lib/siteInfo";
import type { Topic } from "@/lib/support";
import { SupportWidget } from "./SupportWidget";

export type OpenOptions = { topic?: Topic | "contacts"; category?: string };

type Ctx = { enabled: boolean; open: (o?: OpenOptions) => void; setHidden: (hidden: boolean) => void };

const SupportCtx = createContext<Ctx>({ enabled: false, open: () => {}, setHidden: () => {} });

/** Opens the help widget from anywhere under the provider. */
export function useSupport() {
  return useContext(SupportCtx);
}

/** The help widget and its floating «Помощь» button (owner, 05.12): every
 *  help button on the site opens it. Rendered only when the API takes
 *  requests (enabled). */
export function SupportProvider({ enabled, contacts, children }: { enabled: boolean; contacts: Contact[]; children: React.ReactNode }) {
  const [start, setStart] = useState<OpenOptions | null>(null);
  const [session, setSession] = useState(0);
  const [hidden, setHidden] = useState(false);
  const opener = useRef<HTMLElement | null>(null);
  const floating = useRef<HTMLButtonElement>(null);
  const open = useCallback((o: OpenOptions = {}) => {
    opener.current = document.activeElement instanceof HTMLElement ? document.activeElement : null;
    setStart(o);
    setSession((n) => n + 1); // a fresh widget for every opening
  }, []);
  // Back to the button that opened the widget (the floating one if that is gone).
  const close = useCallback(() => {
    const back = opener.current;
    setStart(null);
    requestAnimationFrame(() => (back?.isConnected ? back : floating.current)?.focus());
  }, []);
  const value = useMemo(() => ({ enabled, open, setHidden }), [enabled, open]);
  return (
    <SupportCtx.Provider value={value}>
      {children}
      {enabled && !hidden && (
        start ? (
          <SupportWidget key={session} start={start} contacts={contacts} onClose={close} />
        ) : (
          <button
            ref={floating}
            type="button"
            onClick={() => open()}
            className="fixed bottom-[calc(1rem+var(--cookie-notice-h,0px))] right-4 z-50 max-sm:[html[data-cookie-notice]_&]:hidden flex h-12 items-center gap-2 rounded-full bg-accent px-5 font-semibold text-accent-ink shadow-lift hover:bg-accent-hover transition-transform hover:-translate-y-0.5 focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-accent/30 print:hidden"
          >
            <LifeBuoy className="size-5" aria-hidden />
            Помощь
          </button>
        )
      )}
    </SupportCtx.Provider>
  );
}
