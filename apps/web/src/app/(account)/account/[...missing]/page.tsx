import { notFound } from "next/navigation";

// Unknown addresses under a private section: answered here, per request, so
// the 404 carries this request's CSP nonce (the static 404 has none and its
// scripts would be blocked under the strict policy).
export const dynamic = "force-dynamic";

// Also here: metadata is streamed apart from the page, and a 404 found only
// in the page would arrive after the 200 status was sent.
export function generateMetadata(): never {
  notFound();
}

export default function Missing() {
  notFound();
}
