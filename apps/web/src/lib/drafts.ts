/** Questionnaire drafts kept in the browser before sign-in or saving. */

const prefix = "draft:";
const signedOutKey = "signed-out";

export const draftKey = (slug: string) => `${prefix}${slug}`;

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
    keys.forEach((k) => s.removeItem(k));
  } catch {
    /* storage blocked: nothing stored either */
  }
}

/**
 * Signs this browser out of drafts: clears them and tells the other open
 * tabs (through the storage event) and this tab, so an open constructor stops
 * writing its draft back.
 */
export function announceSignOut() {
  clearDrafts();
  try {
    localStorage.setItem(signedOutKey, String(Date.now()));
  } catch {
    /* blocked */
  }
  if (typeof window !== "undefined") window.dispatchEvent(new Event(signedOutKey));
}

/** Calls cb when this or another tab signs out; returns the unsubscribe. */
export function onSignOut(cb: () => void): () => void {
  if (typeof window === "undefined") return () => {};
  const fromOtherTab = (e: Event) => {
    if ((e as StorageEvent).key === signedOutKey) cb();
  };
  window.addEventListener("storage", fromOtherTab);
  window.addEventListener(signedOutKey, cb);
  return () => {
    window.removeEventListener("storage", fromOtherTab);
    window.removeEventListener(signedOutKey, cb);
  };
}
