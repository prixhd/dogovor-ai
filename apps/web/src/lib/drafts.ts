/** Questionnaire drafts kept in the browser before sign-in or saving. */

const prefix = "draft:";
const signedOutKey = "signed-out";

export const draftKey = (slug: string) => `${prefix}${slug}`;
export const documentDraftKey = (slug: string, id: string) => `${slug}:${id}`;

/** A draft lives 7 days after its last change (owner, 09.12): long enough to
 * come back to a contract, short enough not to keep passport data on a shared
 * computer forever. Signing out removes drafts at once. */
export const DRAFT_TTL_MS = 7 * 24 * 3600 * 1000;

export type Draft = { data: Record<string, unknown>; edits: Record<string, unknown>; docId?: string; title?: string; updatedAt?: string; templateVersion?: number; pending?: boolean };
type Stored = Draft & { savedAt?: number };

const fresh = (d: Stored | null, now: number): d is Stored & { savedAt: number } =>
  !!d && typeof d.savedAt === "number" && now - d.savedAt < DRAFT_TTL_MS;

function parse(raw: string | null): Stored | null {
  if (!raw) return null;
  try {
    const v = JSON.parse(raw) as unknown;
    return v && typeof v === "object" ? (v as Stored) : null;
  } catch {
    return null;
  }
}

/** Writes a draft stamped with the time of this change. */
export function saveDraft(slug: string, d: Draft, storage?: Storage, now = Date.now()) {
  try {
    (storage ?? localStorage).setItem(draftKey(slug), JSON.stringify({ ...d, savedAt: now }));
    return true;
  } catch {
    return false;
  }
}

/** Reads a draft; an expired, undated or broken one is removed. */
export function loadDraft(slug: string, storage?: Storage, now = Date.now()): Draft | null {
  try {
    const s = storage ?? localStorage;
    const raw = s.getItem(draftKey(slug));
    const d = parse(raw);
    if (fresh(d, now)) return d;
    if (raw !== null) s.removeItem(draftKey(slug));
  } catch {
    /* blocked */
  }
  return null;
}

/** Removes expired drafts of every template (on each page load). */
export function pruneDrafts(storage?: Storage, now = Date.now()) {
  try {
    const s = storage ?? localStorage;
    const old: string[] = [];
    for (let i = 0; i < s.length; i++) {
      const k = s.key(i);
      if (k?.startsWith(prefix) && !fresh(parse(s.getItem(k)), now)) old.push(k);
    }
    old.forEach((k) => s.removeItem(k));
  } catch {
    /* blocked */
  }
}

/**
 * Removes all drafts: they can hold passport data and addresses, and the
 * next person at this computer must not see them after sign-out.
 */
export function clearDrafts(storage?: Storage) {
  try {
    const s = storage ?? localStorage;
    const keys: string[] = [];
    for (let i = 0; i < s.length; i++) {
      const k = s.key(i);
      if (k?.startsWith(prefix)) keys.push(k);
    }
    let ok = true;
    for (const key of keys) {
      try { s.removeItem(key); } catch { ok = false; }
    }
    return ok;
  } catch {
    return false;
  }
}

/** Session drafts only live inside this tab and are cleared on sign-out. */
export function clearSessionDrafts() {
  try {
    clearDrafts(sessionStorage);
  } catch {
    /* storage blocked */
  }
}

/**
 * Signs this browser out of drafts: clears them and tells the other open
 * tabs (through the storage event) and this tab, so an open constructor stops
 * writing its draft back.
 */
export function announceSignOut() {
  clearDrafts();
  clearSessionDrafts();
  try {
    localStorage.setItem(signedOutKey, String(Date.now()));
  } catch {
    /* blocked */
  }
  if (typeof window !== "undefined") window.dispatchEvent(new Event(signedOutKey));
}

/** Calls cb when this or another tab signs out; returns the unsubscribe. */
export function onSignOut(cb: () => void): () => void {
  return listenForDraftEvent(signedOutKey, cb);
}

const clearedKey = "drafts-cleared";

export function clearQuestionnaires(): boolean {
  const ok = clearDrafts();
  window.dispatchEvent(new Event(clearedKey));
  try {
    localStorage.setItem(clearedKey, crypto.randomUUID());
    return ok;
  } catch {
    return false;
  }
}

export function onDraftsCleared(cb: () => void) {
  return listenForDraftEvent(clearedKey, cb);
}

function listenForDraftEvent(key: string, cb: () => void) {
  if (typeof window === "undefined") return () => {};
  const fromOtherTab = (e: Event) => {
    if ((e as StorageEvent).key === key) cb();
  };
  window.addEventListener("storage", fromOtherTab);
  window.addEventListener(key, cb);
  return () => {
    window.removeEventListener("storage", fromOtherTab);
    window.removeEventListener(key, cb);
  };
}
