import type { Metadata } from "next";
import { Suspense } from "react";
import { ResetForm } from "@/components/auth/AccountFlows";

export const metadata: Metadata = { title: "Новый пароль", robots: { index: false } };

export default function Page() {
  return (
    <Suspense>
      <ResetForm />
    </Suspense>
  );
}
