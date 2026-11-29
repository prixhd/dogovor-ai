"use client";

import { ArrowRight } from "lucide-react";
import { LinkButton } from "@/components/ui/Button";
import { useAuth } from "@/lib/auth";

/** The free tariff button: sign up for guests, start a document when signed in. */
export function FreeCTA() {
  const { user } = useAuth();
  return user ? (
    <LinkButton href="/catalog" className="w-full">Создать документ<ArrowRight className="size-4" /></LinkButton>
  ) : (
    <LinkButton href="/register" className="w-full">Начать бесплатно<ArrowRight className="size-4" /></LinkButton>
  );
}
