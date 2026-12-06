import { parseRatesAnswer, type RatesAnswer } from "./duty";

/** The state duty rates for the calculator page, read on the server (GET
 *  /duty/rates, cached 5 minutes). null when the API is unreachable or
 *  answers oddly: the page then says the duty calculator is unavailable
 *  rather than count by rates that may be outdated. */
export async function fetchDutyRates(): Promise<RatesAnswer | null> {
  const base = process.env.API_INTERNAL_URL ?? "http://localhost:8080";
  try {
    const r = await fetch(`${base}/duty/rates`, { next: { revalidate: 300 } });
    if (!r.ok) return null;
    return parseRatesAnswer(await r.json());
  } catch {
    return null;
  }
}
