import type { Metadata } from "next";
import { CheckResult } from "@/components/check/CheckResult";

export const metadata: Metadata = { title: "Результат проверки договора", robots: { index: false } };

type Props = { params: Promise<{ id: string }> };

export default async function CheckResultPage({ params }: Props) {
  return <CheckResult id={(await params).id} />;
}
