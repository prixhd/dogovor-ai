"use client";

import { useState } from "react";
import { FilePlus2, History, MessageSquare, Plus } from "lucide-react";
import { DraftForm } from "./DraftForm";
import { HistoryList } from "./HistoryList";
import { PublicChat } from "./PublicChat";
import type { ThreadItem } from "./ChatThread";
import { useToast } from "@/components/ui/Toast";
import { api } from "@/lib/api";
import type { Citation } from "@/lib/ai";
import type { AITab } from "@/lib/aiSection";
import { cn } from "@/lib/cn";

const tabs: [AITab, string, typeof MessageSquare][] = [
  ["ask", "Вопрос по нормам", MessageSquare],
  ["draft", "Составить документ", FilePlus2],
  ["history", "История", History],
];

type Msg = { role: "user" | "assistant"; content: string; citations: Citation[] };

/**
 * The AI section: questions about norms, drafting a document and history.
 * Panels stay mounted (hidden) so switching tabs keeps the chat.
 */
export function AISection({ initialTab, q }: { initialTab: AITab; q: string }) {
  const [tab, setTab] = useState<AITab>(initialTab);
  const [conv, setConv] = useState<{ id: string; items: ThreadItem[] } | null>(null);
  const [chatKey, setChatKey] = useState(0);
  const toast = useToast();

  const openChat = async (id: string) => {
    try {
      const r = await api<{ messages: Msg[] }>(`/ai/conversations/${id}`);
      setConv({ id, items: r.messages.map((m) => ({ role: m.role, content: m.content, citations: m.citations })) });
      setChatKey((k) => k + 1);
      setTab("ask");
    } catch (e) {
      toast(e instanceof Error ? e.message : "Не удалось открыть диалог", "error");
    }
  };
  const newChat = () => {
    setConv(null);
    setChatKey((k) => k + 1);
  };

  return (
    <div className="flex flex-col gap-4">
      <div role="tablist" aria-label="Режим ИИ-помощника" className="flex gap-1 self-start overflow-x-auto rounded-full border border-line bg-surface p-1">
        {tabs.map(([k, label, Icon]) => (
          <button
            key={k}
            role="tab"
            id={`ai-tab-${k}`}
            aria-selected={tab === k}
            aria-controls={`ai-panel-${k}`}
            onClick={() => setTab(k)}
            className={cn("flex h-10 shrink-0 items-center gap-2 rounded-full px-4 text-sm font-medium transition-colors", tab === k ? "bg-ai-strong text-surface" : "text-text-2 hover:text-text")}
          >
            <Icon className="size-4" />{label}
          </button>
        ))}
      </div>

      <div role="tabpanel" id="ai-panel-ask" aria-labelledby="ai-tab-ask" hidden={tab !== "ask"} className="flex flex-col gap-3">
        {conv && (
          <button onClick={newChat} className="flex items-center gap-1.5 self-start text-sm font-medium text-ai-strong hover:underline"><Plus className="size-4" />Новый диалог</button>
        )}
        <PublicChat key={chatKey} initialQuestion={chatKey === 0 && initialTab === "ask" ? q : undefined} conversation={conv} tall />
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
