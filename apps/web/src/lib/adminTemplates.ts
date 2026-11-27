import type { TagTone } from "@/components/ui/Card";
import type { RenderedDoc, Template } from "./template";

export type VersionStatus = "draft" | "review" | "reviewed";
export type TemplateRow = { slug: string; title: string; publishedVersion: number | null; latestVersion: number; latestStatus: VersionStatus; updatedAt: string };
export type VersionInfo = { slug: string; version: number; status: VersionStatus; reviewedBy?: string; reviewedAt?: string; createdAt: string; publishedAt?: string; source?: string };
export type Diagnostic = { line: number; message: string; warning?: boolean };
export type CheckResult = { diagnostics: Diagnostic[]; template?: Template; document?: RenderedDoc; dataErrors?: Record<string, string> };

export const statusLabels: Record<VersionStatus, { label: string; tone: TagTone }> = {
  draft: { label: "черновик", tone: "gray" },
  review: { label: "на проверке", tone: "amber" },
  reviewed: { label: "проверен", tone: "green" },
};

/** Minimal valid template used for "create from scratch". */
export const blankBody = `roles:
  - { id: side_a, label: Сторона А, kinds: [person, ip, org] }
  - { id: side_b, label: Сторона Б, kinds: [person, ip, org] }

steps:
  - id: general
    title: Общие сведения
    fields:
      - { id: city, label: "Город", type: text, required: true, default: "Москва" }
      - { id: date, label: "Дата", type: date, required: true }

body:
  - { id: title, style: title, text: "НАЗВАНИЕ ДОКУМЕНТА" }
  - { id: place, style: subtitle, text: "г. {{city}}                                        {{date}}" }
  - { id: h-subject, style: heading, text: "ПРЕДМЕТ" }
  - { id: subject-1, style: clause, text: "Текст первого пункта." }
`;
