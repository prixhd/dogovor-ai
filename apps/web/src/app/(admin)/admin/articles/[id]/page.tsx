"use client";

import { use } from "react";
import { SectionGuard } from "@/components/admin/AdminShell";
import { ArticleEditor } from "@/components/articles/ArticleEditor";

export default function AdminArticlePage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  return (
    <SectionGuard section="articles">
      <ArticleEditor id={id} />
    </SectionGuard>
  );
}
