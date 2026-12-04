import { Send } from "lucide-react";
import { buttonClass } from "@/components/ui/Button";
import type { Contact } from "@/lib/siteInfo";

/** Opens a chat with the lawyer in Telegram (a new tab: the site stays open). */
export function LawyerButton({ lawyer, variant = "primary", className }: { lawyer: Contact; variant?: "primary" | "secondary"; className?: string }) {
  return (
    <a href={lawyer.href} target="_blank" rel="noopener noreferrer" className={buttonClass(variant, "lg", className)}>
      <Send className="size-4" aria-hidden />
      Написать юристу в Telegram
    </a>
  );
}
