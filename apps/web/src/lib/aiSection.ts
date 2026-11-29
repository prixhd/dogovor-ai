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

/** Where a saved document opens: AI documents have no template. */
export function docHref(d: { id: string; templateSlug: string }): string {
  return d.templateSlug ? `/c/${d.templateSlug}?doc=${d.id}` : `/d/${d.id}`;
}

export type Conversation = { id: string; kind: "chat" | "draft"; title: string; documentId?: string; createdAt: string; updatedAt: string };
