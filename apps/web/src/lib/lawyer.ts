/** «Наш юрист»: requests to the site's lawyer (API client and window steps). */
import { api, ApiError } from "./api";
import type { Data, Edits, RenderedDoc } from "./template";

export type LawyerStatus = "new" | "answered" | "closed";
export type LawyerRequest = {
  id: string;
  documentId?: string;
  templateSlug: string;
  templateVersion: number;
  title: string;
  complete: boolean;
  status: LawyerStatus;
  topic: "lawyer" | "support";
  category: string;
  guestEmail?: string;
  unread: number;
  createdAt: string;
  updatedAt: string;
};
export type LawyerMessage = { id?: number; author: "user" | "staff"; text: string; createdAt: string };
export type Missing = { id: string; label: string };

export const LAWYER_POLL_MS = 20_000;

const statusLabels: Record<LawyerStatus, string> = { new: "Ждёт ответа", answered: "Юрист ответил", closed: "Закрыто" };

/** A request's status in words; requests about the site have no lawyer. */
export function statusLabel(r: Pick<LawyerRequest, "topic" | "status">): string {
  if (r.topic === "support" && r.status === "answered") return "Есть ответ";
  return statusLabels[r.status];
}

/** The heading of the staff's answer box. */
export const replyLabel = (topic: LawyerRequest["topic"]) => (topic === "support" ? "Ответ" : "Ответ юриста");

/** A second send for a document whose request is still open. */
export class OpenExistsError extends Error {
  constructor(public id: string) {
    super("По этому документу уже есть открытое обращение");
  }
}

export type ChatStep = "ask" | "login" | "incomplete" | "compose" | "thread";

/** Which screen the window shows. `missing` is null until completeness is checked. */
export function nextStep(s: { signedIn: boolean; missing: Missing[] | null; partialOk: boolean; requestId: string | null }): ChatStep {
  if (s.requestId) return "thread";
  if (!s.signedIn) return "login";
  if (s.missing === null) return "ask";
  if (s.missing.length > 0 && !s.partialOk) return "incomplete";
  return "compose";
}

/** Lists empty required fields. With a saved document the server checks
 *  against that document's own template version. */
export async function checkRequest(templateSlug: string, data: Data, documentId?: string | null): Promise<Missing[]> {
  const json = documentId ? { templateSlug, data, documentId } : { templateSlug, data };
  const r = await api<{ missing: Missing[] }>("/lawyer/requests/check", { method: "POST", json });
  return r.missing;
}

export type CreateBody = { templateSlug: string; documentId?: string | null; data: Data; edits: Edits; title?: string; message?: string; partial: boolean };

export async function createRequest(body: CreateBody): Promise<LawyerRequest> {
  try {
    const r = await api<{ request: LawyerRequest }>("/lawyer/requests", { method: "POST", json: { ...body, documentId: body.documentId ?? undefined } });
    return r.request;
  } catch (e) {
    if (e instanceof ApiError && e.status === 409 && e.fields?.id) throw new OpenExistsError(e.fields.id);
    throw e;
  }
}

/** The open request for a saved document, or null. */
export async function openRequestFor(docId: string): Promise<string | null> {
  try {
    const r = await api<{ id: string }>(`/lawyer/requests/open?doc=${encodeURIComponent(docId)}`);
    return r.id;
  } catch (e) {
    if (e instanceof ApiError && e.status === 404) return null;
    throw e;
  }
}

export const getRequest = (id: string) => api<{ request: LawyerRequest; messages: LawyerMessage[] }>(`/lawyer/requests/${id}`);
export const sendMessage = (id: string, text: string) => api<{ message: LawyerMessage }>(`/lawyer/requests/${id}/messages`, { method: "POST", json: { text } });
export const listRequests = () => api<{ requests: LawyerRequest[] }>("/lawyer/requests").then((r) => r.requests);
export const deleteRequest = (id: string) => api<void>(`/lawyer/requests/${id}`, { method: "DELETE" });

export const adminList = (status?: LawyerStatus, topic?: "lawyer" | "support") => {
  const q = new URLSearchParams();
  if (status) q.set("status", status);
  if (topic) q.set("topic", topic);
  const qs = q.toString();
  return api<{ requests: LawyerRequest[] }>(`/admin/lawyer-requests${qs ? `?${qs}` : ""}`).then((r) => r.requests);
};
export const adminGet = (id: string) =>
  api<{ request: LawyerRequest; messages: LawyerMessage[]; document: RenderedDoc | null }>(`/admin/lawyer-requests/${id}`);
export const adminReply = (id: string, text: string) => api<{ message: LawyerMessage }>(`/admin/lawyer-requests/${id}/messages`, { method: "POST", json: { text } });
export const adminSetStatus = (id: string, status: "closed" | "new") => api<{ status: string }>(`/admin/lawyer-requests/${id}`, { method: "PATCH", json: { status } });
