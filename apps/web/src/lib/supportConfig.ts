// Server side only (reads API_INTERNAL_URL).
/** Whether the API takes help requests (someone gets them); the site shows
 *  the widget and the lawyer pages only then. False on any error. */
export async function supportEnabled(): Promise<boolean> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const r = await fetch(`${base}/support/config`, { next: { revalidate: 60 } });
    if (!r.ok) return false;
    return ((await r.json()) as { enabled?: boolean }).enabled === true;
  } catch {
    return false;
  }
}
