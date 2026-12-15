"use client";

import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api } from "./api";
import type { Role } from "./roles";
import { announceSignOut, clearSessionDrafts, onSignOut, pruneDrafts } from "@/lib/drafts";

// Remembers that this browser had a session, to notice when it has expired.
const hadSessionKey = "had-session";

function rememberSession(signedIn: boolean) {
  try {
    if (signedIn) {
      localStorage.setItem(hadSessionKey, "1");
    } else if (localStorage.getItem(hadSessionKey)) {
      localStorage.removeItem(hadSessionKey);
      announceSignOut(); // the session ended without «Выйти»: drafts go too
    }
  } catch {
    /* storage blocked */
  }
}

export type User = { id: string; email: string; name: string; role: Role; emailVerified: boolean; hasPassword: boolean };

type AuthState = { user: User | null; loading: boolean; refresh: () => Promise<void>; logout: () => Promise<void> };

const AuthCtx = createContext<AuthState>({ user: null, loading: true, refresh: async () => {}, logout: async () => {} });

export function AuthProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [loading, setLoading] = useState(true);
  const refresh = useCallback(async () => {
    try {
      const r = await api<{ user: User | null }>("/auth/me");
      setUser(r.user);
      rememberSession(!!r.user);
    } catch {
      // A failed check (429 from the rate limit, 5xx, no network) says nothing
      // about the session: keep what we know. Signed out is {user: null}.
    } finally {
      setLoading(false);
    }
  }, []);
  const logout = useCallback(async () => {
    await api("/auth/logout", { method: "POST" }).catch(() => {});
    rememberSession(false);
    announceSignOut();
    setUser(null);
  }, []);
  useEffect(() => {
    refresh();
  }, [refresh]);
  // Drafts older than DRAFT_TTL_MS leave this computer on any page load.
  useEffect(() => pruneDrafts(), []);
  // Signed out in another tab: this tab follows.
  useEffect(() => onSignOut(() => {
    clearSessionDrafts();
    setUser(null);
  }), []);
  return <AuthCtx.Provider value={{ user, loading, refresh, logout }}>{children}</AuthCtx.Provider>;
}

export function useAuth() {
  return useContext(AuthCtx);
}
