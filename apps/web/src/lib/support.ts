/** The help widget: steps, categories and the API client. */
import { api } from "./api";
import type { LawyerRequest } from "./lawyer";

export type Topic = "lawyer" | "support";

/** The widget's second question; the same lists as the server. */
export const categories: Record<Topic, { id: string; label: string }[]> = {
  lawyer: [
    { id: "draft", label: "Составить документ" },
    { id: "review", label: "Проверить документ" },
    { id: "court", label: "Судебные документы" },
    { id: "other", label: "Другое" },
  ],
  support: [
    { id: "login", label: "Не могу войти" },
    { id: "document", label: "Ошибка в документе" },
    { id: "billing", label: "Оплата и тарифы" },
    { id: "other", label: "Другое" },
  ],
};

export const categoryLabel = (topic: string, id: string) =>
  categories[topic as Topic]?.find((c) => c.id === id)?.label ?? (id === "document_chat" ? "По документу" : id);

export type WidgetStep = "topic" | "category" | "wait" | "login" | "compose" | "sent" | "thread" | "contacts";

/** Which screen the widget shows. */
export function widgetStep(s: { topic: Topic | "contacts" | null; category: string | null; signedIn: boolean; authLoading?: boolean; requestId: string | null; sentTo: string | null }): WidgetStep {
  if (s.topic === null) return "topic";
  if (s.topic === "contacts") return "contacts";
  if (s.requestId) return "thread";
  if (s.sentTo) return "sent";
  if (!s.category) return "category";
  if (s.authLoading) return "wait"; // the guest step must not flash for a user
  if (s.topic === "lawyer" && !s.signedIn) return "login";
  return "compose";
}

/** The address a reply goes to: the account's for a user, else the typed one. */
export const sentAddress = (userEmail: string | null, typed: string) => (userEmail ?? typed).trim().toLowerCase();

export const MESSAGE_MIN = 10;
export const MESSAGE_MAX = 2000;

/** Cuts a question to MESSAGE_MAX characters (code points, as the server
 *  counts runes): String.slice counted UTF-16 units, split an emoji at the
 *  edge in half and kept only 1000 emoji. */
export function clipMessage(text: string): string {
  if (text.length <= MESSAGE_MAX) return text; // fewer units means fewer characters
  return [...text].slice(0, MESSAGE_MAX).join("");
}

/** What is wrong with a question, or null. */
// visible: a character other than a space, a control or a format
// character (U+200B and the like); the server counts a message without one
// as empty. Format characters inside text (ZWJ in emoji) count as usual.
const visible = /[^\s\p{Cc}\p{Cf}]/u;

export function messageError(text: string): string | null {
  // Counted as the server counts: control characters dropped (a line break
  // stays, a tab is a space), spaces at the ends trimmed.
  const clean = text.replace(/\t/g, " ").replace(/[^\P{Cc}\n]/gu, "").trim();
  const n = [...clean].length;
  if (n < MESSAGE_MIN || !visible.test(clean)) return "Напишите хотя бы 10 символов";
  if (n > MESSAGE_MAX) return "Не длиннее 2000 символов";
  return null;
}

// atom: the dot-atom of RFC 5322, as Go's net/mail reads it.
const atom = "[A-Za-z0-9!#$%&'*+/=?^_`{|}~-]+";
const dotAtom = `${atom}(?:\\.${atom})*`;
const addrSpec = new RegExp(`^${dotAtom}@${atom}(?:\\.${atom})+$`);

// guestEmailOk is the server's rule for a guest's address (validEmail, as at
// sign-up): a plain Latin address with a dot in the domain, at most 254
// characters. Quoted local parts, which net/mail also takes, are refused
// here: nobody types them into a help form.
export function guestEmailOk(email: string): boolean {
  const e = email.trim();
  return e.length <= 254 && addrSpec.test(e);
}

export type SupportBody = { topic: Topic; category: string; message: string; email?: string; website?: string; captchaToken?: string };

export async function createSupportRequest(body: SupportBody): Promise<{ request?: LawyerRequest; sent?: true }> {
  return api<{ request?: LawyerRequest; sent?: true }>("/support/requests", { method: "POST", json: body });
}
