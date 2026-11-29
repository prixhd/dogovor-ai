import type { Metadata } from "next";
import { AIDocument } from "@/components/aidoc/AIDocument";

export const metadata: Metadata = { title: "Документ, составленный ИИ", robots: { index: false } };

type Props = { params: Promise<{ id: string }> };

export default async function AIDocumentPage({ params }: Props) {
  return <AIDocument id={(await params).id} />;
}
