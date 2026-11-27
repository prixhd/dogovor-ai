"use client";

import { use } from "react";
import { SectionGuard } from "@/components/admin/AdminShell";
import { TemplateEditor } from "@/components/admin/template-editor/TemplateEditor";

export default function TemplateEditorPage({ params }: { params: Promise<{ slug: string }> }) {
  const { slug } = use(params);
  return (
    <SectionGuard section="templates">
      <TemplateEditor slug={slug} />
    </SectionGuard>
  );
}
