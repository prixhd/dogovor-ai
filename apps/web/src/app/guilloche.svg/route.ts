import { guillocheSvg } from "@/lib/guilloche";

// Built once: the rosette never changes between requests.
export const dynamic = "force-static";

export function GET() {
  return new Response(guillocheSvg(), {
    headers: { "Content-Type": "image/svg+xml", "Cache-Control": "public, max-age=86400" },
  });
}
