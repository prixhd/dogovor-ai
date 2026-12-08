import { Children, cloneElement, isValidElement, type ReactElement, type ReactNode } from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "@/lib/cn";

/*
 * The API of shadcn's Accordion (Accordion, AccordionItem, AccordionTrigger,
 * AccordionContent) on native <details>: answers stay in the HTML for search
 * engines, it works without JavaScript and needs no client bundle. Items of
 * one Accordion share a `name`, so opening one closes the others (like
 * type="single" collapsible). The smooth opening is in globals.css.
 */

type ItemProps = { children: ReactNode; className?: string; open?: boolean; name?: string };

export function Accordion({ name, children, className }: { name: string; children: ReactNode; className?: string }) {
  return (
    <div className={cn("divide-y divide-line", className)}>
      {Children.map(children, (c) => (isValidElement(c) && c.type === AccordionItem ? cloneElement(c as ReactElement<ItemProps>, { name }) : c))}
    </div>
  );
}

export function AccordionItem({ children, className, open, name }: ItemProps) {
  return (
    <details name={name} open={open} className={cn("group", className)}>
      {children}
    </details>
  );
}

export function AccordionTrigger({ children, className }: { children: ReactNode; className?: string }) {
  return (
    <summary
      className={cn(
        "flex cursor-pointer list-none items-center justify-between gap-4 rounded-lg py-5 text-left font-display text-lg font-bold transition-colors hover:text-accent-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/50 [&::-webkit-details-marker]:hidden",
        className,
      )}
    >
      {children}
      <span aria-hidden className="grid size-8 shrink-0 place-items-center rounded-full bg-surface-2 transition-transform duration-200 group-open:rotate-180">
        <ChevronDown className="size-4" />
      </span>
    </summary>
  );
}

export function AccordionContent({ children, className }: { children: ReactNode; className?: string }) {
  return <div className={cn("pb-6 leading-relaxed text-text-2", className)}>{children}</div>;
}
