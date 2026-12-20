import { CitationNotice, NormChip } from "./NormChip";
import type { Finding } from "@/lib/check";

/** All articles a finding mentions, each checked against the norms base. */
export function Norms({ f }: { f: Finding }) {
  if (f.citations?.length) return <>{f.citations.map((c) => <NormChip key={c.ref} norm={c.ref} verified={c.verified} title={c.title} />)}<CitationNotice /></>;
  if (f.norm) return <><NormChip norm={f.norm} verified={f.verified} /><CitationNotice /></>;
  return null;
}
