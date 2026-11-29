/** Questionnaire drafts kept in the browser before sign-in or saving. */

const prefix = "draft:";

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
