/** The cookie notice is shown until dismissed in this browser. */

const key = "cookie-notice";

export function cookieNoticeSeen(storage?: Storage): boolean {
  try {
    return (storage ?? localStorage).getItem(key) === "1";
  } catch {
    return false; // storage blocked: show it, dismissing just hides it for now
  }
}

export function markCookieNoticeSeen(storage?: Storage) {
  try {
    (storage ?? localStorage).setItem(key, "1");
  } catch {
    /* blocked */
  }
}
