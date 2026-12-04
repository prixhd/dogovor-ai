import { Send } from "lucide-react";
import { buttonClass } from "@/components/ui/Button";
import { cn } from "@/lib/cn";
import type { Contact } from "@/lib/siteInfo";

/** Opens a chat with the lawyer in Telegram (a new tab: the site stays open).
 *  On a phone the label may wrap: one line is wider than a card at 375px.
 *  cn only joins, so the overrides of buttonClass need "!". */
export function LawyerButton({ lawyer, variant = "primary", className }: { lawyer: Contact; variant?: "primary" | "secondary"; className?: string }) {
  return (
    <a href={lawyer.href} target="_blank" rel="noopener noreferrer" className={buttonClass(variant, "lg", cn("h-auto! min-h-14 max-w-full whitespace-normal! px-5! py-3 text-center sm:px-7!", className))}>
      <Send className="size-4" aria-hidden />
      Написать юристу в Telegram
    </a>
  );
}
