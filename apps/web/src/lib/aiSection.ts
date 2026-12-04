/** Tabs of the AI section (/ai). */
export type AITab = "ask" | "draft" | "history";

/** Initial tab from the URL: ?mode=draft (catalog link) or ?tab=history. */
export function tabFromParams(mode?: string, tab?: string): AITab {
  if (mode === "draft" || tab === "draft") return "draft";
  if (tab === "history") return "history";
  return "ask";
}

/** Query string for a tab (and the open dialog): "", "mode=draft", "tab=history", "c=<id>". */
export function tabQuery(tab: AITab, conversationId?: string): string {
  if (tab === "draft") return "mode=draft";
  if (tab === "history") return "tab=history";
  return conversationId ? `c=${encodeURIComponent(conversationId)}` : "";
}

/** Where a saved document opens: checks, AI documents, template documents. */
export function docHref(d: { id: string; templateSlug: string; category?: string; checkFindings?: unknown }): string {
  if (d.category === "check" || d.checkFindings) return `/check/${d.id}`;
  return d.templateSlug ? `/c/${d.templateSlug}?doc=${d.id}` : `/d/${d.id}`;
}

export type Conversation = { id: string; kind: "chat" | "draft" | "check"; title: string; documentId?: string; createdAt: string; updatedAt: string };

/** Examples under the chat: tasks a person brings (client, 04.12: no questions about norms). */
export const taskExamples: string[] = [
  "Сдаю квартиру, нужен договор аренды",
  "Беру сотрудника на работу, нужен трудовой договор",
  "Даю деньги в долг знакомому, нужен договор займа",
];
