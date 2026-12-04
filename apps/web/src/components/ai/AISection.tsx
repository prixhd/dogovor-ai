"use client";

import { useEffect, useRef, useState } from "react";
import { FilePlus2, History, MessageSquare, Plus } from "lucide-react";
import { DraftForm } from "./DraftForm";
import { HistoryList } from "./HistoryList";
import { PublicChat } from "./PublicChat";
import type { ThreadItem } from "./ChatThread";
import { useToast } from "@/components/ui/Toast";
import { api } from "@/lib/api";
import type { Citation, DutyCard } from "@/lib/ai";
import { takeQuestion } from "@/lib/aiQuestion";
import { tabQuery, type AITab } from "@/lib/aiSection";
import { cn } from "@/lib/cn";
import { Glider } from "@/components/ui/Glider";

const tabs: [AITab, string, typeof MessageSquare][] = [
  ["ask", "Подобрать документ", MessageSquare],
  ["draft", "Составить документ", FilePlus2],
  ["history", "История", History],
];

type Msg = { role: "user" | "assistant"; content: string; citations: Citation[]; duty?: DutyCard };

/**
 * The AI section: picking a document for a task, drafting a document and history.
 * Panels stay mounted (hidden) so switching tabs keeps the chat. The tab and
 * the open dialog live in the URL (?tab=…, ?c=…), so a reload returns to them.
 */
export function AISection({ initialTab, q, initialConversation }: { initialTab: AITab; q: string; initialConversation?: string }) {
  const [tab, setTab] = useState<AITab>(initialTab);
  const [conv, setConv] = useState<{ id: string; items: ThreadItem[] } | null>(null);
  const [activeId, setActiveId] = useState<string | undefined>(undefined);
  const [chatKey, setChatKey] = useState(0);
  const tabRefs = useRef<Record<string, HTMLButtonElement | null>>({});
  const toast = useToast();
  // A story typed on the home page arrives through sessionStorage (no names
  // or sums in the address); the older ?q= link still works.
  const [handed, setHanded] = useState("");
  useEffect(() => {
    if (!q && initialTab === "ask") {
      const t = takeQuestion();
      if (t) setHanded(t);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  // Keep the address in sync without a navigation (no re-render of the page).
  const syncUrl = (t: AITab, c?: string) => {
    const qs = tabQuery(t, c);
    window.history.replaceState(null, "", window.location.pathname + (qs ? `?${qs}` : ""));
  };
  const select = (t: AITab) => {
    setTab(t);
    syncUrl(t, t === "ask" ? activeId : undefined);
  };

  const openChat = async (id: string) => {
    try {
      const r = await api<{ messages: Msg[] }>(`/ai/conversations/${id}`);
      setConv({ id, items: r.messages.map((m) => ({ role: m.role, content: m.content, citations: m.citations, duty: m.duty })) });
      setActiveId(id);
      setChatKey((k) => k + 1);
      setTab("ask");
      syncUrl("ask", id);
    } catch (e) {
      toast(e instanceof Error ? e.message : "Не удалось открыть диалог", "error");
      syncUrl("ask");
    }
  };
  const newChat = () => {
    setConv(null);
    setActiveId(undefined);
    setChatKey((k) => k + 1);
    syncUrl("ask");
  };
  const onConversation = (id: string) => {
    setActiveId(id);
    syncUrl("ask", id);
  };

  // A dialog in the URL (?c=) is reopened after a reload.
  useEffect(() => {
    if (initialConversation) openChat(initialConversation);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [initialConversation]);

  // Arrow keys move between tabs (WAI-ARIA tabs pattern, automatic activation).
  const onKey = (e: React.KeyboardEvent) => {
    const i = tabs.findIndex(([k]) => k === tab);
    const next = { ArrowRight: i + 1, ArrowLeft: i - 1, Home: 0, End: tabs.length - 1 }[e.key];
    if (next === undefined) return;
    e.preventDefault();
    const k = tabs[(next + tabs.length) % tabs.length][0];
    select(k);
    tabRefs.current[k]?.focus();
  };

  return (
    <div className="flex flex-col gap-4">
      <div role="tablist" aria-label="Режим ИИ-помощника" onKeyDown={onKey} className="relative flex gap-1 self-start overflow-x-auto rounded-full border border-line bg-surface p-1">
        <Glider className="rounded-full bg-ai-strong" />
        {tabs.map(([k, label, Icon]) => (
          <button
            key={k}
            ref={(el) => {
              tabRefs.current[k] = el;
            }}
            type="button"
            role="tab"
            id={`ai-tab-${k}`}
            aria-selected={tab === k}
            aria-controls={`ai-panel-${k}`}
            tabIndex={tab === k ? 0 : -1}
            onClick={() => select(k)}
            className={cn("relative flex h-10 shrink-0 items-center gap-2 rounded-full px-4 text-sm font-medium transition-colors", tab === k ? "text-surface" : "text-text-2 hover:text-text")}
          >
            <Icon className="size-4" />{label}
          </button>
        ))}
      </div>

      <div role="tabpanel" id="ai-panel-ask" aria-labelledby="ai-tab-ask" hidden={tab !== "ask"} className="flex flex-col gap-3">
        {activeId && (
          <button type="button" onClick={newChat} className="flex items-center gap-1.5 self-start text-sm font-medium text-ai-strong hover:underline"><Plus className="size-4" />Новый диалог</button>
        )}
        <PublicChat key={chatKey} initialQuestion={chatKey === 0 && initialTab === "ask" ? q || handed || undefined : undefined} conversation={conv} onConversation={onConversation} tall />
      </div>
      <div role="tabpanel" id="ai-panel-draft" aria-labelledby="ai-tab-draft" hidden={tab !== "draft"}>
        <DraftForm initial={initialTab === "draft" ? q : ""} />
      </div>
      <div role="tabpanel" id="ai-panel-history" aria-labelledby="ai-tab-history" hidden={tab !== "history"}>
        <HistoryList active={tab === "history"} onOpenChat={openChat} />
      </div>
    </div>
  );
}
