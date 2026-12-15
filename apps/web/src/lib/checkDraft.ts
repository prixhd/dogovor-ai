import { draftKey } from "./drafts";
import type { Decision } from "./check";
import type { Edits } from "./template";

export type CheckChanges = { edits: Edits; decisions: Record<string, Decision> };

export type PendingCheck = {
  revision: string;
  changes: CheckChanges;
  inFlight?: CheckChanges;
};

export const checkDraftKey = (userId: string, documentId: string) => draftKey(`check:${userId}:${documentId}`);

export function readCheckDraft(key: string): PendingCheck | null {
  try {
    const raw = sessionStorage.getItem(key);
    if (!raw) return null;
    const draft: PendingCheck = JSON.parse(raw);
    return typeof draft?.revision === "string" && draft.changes?.edits && draft.changes?.decisions ? draft : null;
  } catch {
    return null;
  }
}

export function writeCheckDraft(key: string, draft: PendingCheck | null): boolean {
  try {
    if (draft) sessionStorage.setItem(key, JSON.stringify(draft));
    else sessionStorage.removeItem(key);
    return true;
  } catch {
    return false;
  }
}

function signature({ edits, decisions }: CheckChanges): string {
  return JSON.stringify([
    Object.entries(decisions).sort(),
    Object.entries(edits.replaced ?? {}).sort(),
    [...(edits.deleted ?? [])].sort(),
    (edits.inserted ?? []).map(({ id, after, style, text }) => [id, after, style, text]),
  ]);
}

export function sameCheckChanges(left: CheckChanges, right: CheckChanges): boolean {
  return signature(left) === signature(right);
}
