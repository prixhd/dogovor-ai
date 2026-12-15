// Server side only (reads API_INTERNAL_URL).
export async function supportStatus(): Promise<"enabled" | "disabled" | "unavailable"> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const r = await fetch(`${base}/support/config`, { next: { revalidate: 60 }, signal: AbortSignal.timeout(3000) });
    if (!r.ok) return "unavailable";
    const { enabled } = await r.json();
    if (typeof enabled !== "boolean") return "unavailable";
    return enabled ? "enabled" : "disabled";
  } catch {
    return "unavailable";
  }
}

/** Show entry points only when requests can be accepted. */
export async function supportEnabled(): Promise<boolean> {
  return await supportStatus() === "enabled";
}
