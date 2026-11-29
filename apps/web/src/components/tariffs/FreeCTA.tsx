"use client";

import { ArrowRight } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { Skeleton } from "@/components/ui/Card";
import { useAuth } from "@/lib/auth";

/**
 * The free tariff button: sign up for guests, start a document when signed in.
 * Until the session is known, a placeholder keeps signed-in users from seeing
 * (and clicking) «Начать бесплатно».
 */
export function FreeCTA() {
  const { user, loading } = useAuth();
  if (loading) return <Skeleton className="h-11 w-full rounded-full" />;
  return user ? (
    <LinkButton href="/catalog" className="w-full">Создать документ<ArrowRight className="size-4" /></LinkButton>
  ) : (
    <LinkButton href="/register" className="w-full">Начать бесплатно<ArrowRight className="size-4" /></LinkButton>
  );
}
