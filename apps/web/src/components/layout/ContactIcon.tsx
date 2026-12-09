import { Mail, Phone, Send } from "lucide-react";
import { cn } from "@/lib/cn";
import type { Contact } from "@/lib/siteInfo";

const icons = { email: Mail, phone: Phone, telegram: Send } as const;

/** Icon for a contact kind (Send, the paper plane, stands in for Telegram:
 *  lucide has no brand marks). Decorative: the label is read separately. */
export function ContactIcon({ kind, className }: { kind: Contact["kind"]; className?: string }) {
  const Icon = icons[kind];
  return <Icon aria-hidden="true" className={cn("size-4 shrink-0", className)} />;
}
