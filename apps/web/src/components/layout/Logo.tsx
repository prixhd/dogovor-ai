import Link from "next/link";
import styles from "./Logo.module.css";
import { cn } from "@/lib/cn";

export function LogoMark({ className }: { className?: string }) {
  return <span aria-hidden className={cn(styles.wheel, "size-8 shrink-0", className)} />;
}

export function Logo({ className }: { className?: string }) {
  return (
    <Link href="/" className={cn("flex items-center gap-2.5 text-2xl font-semibold tracking-[-0.072em]", className)} aria-label="договор.ai: на главную">
      <LogoMark />
      <span translate="no">
        договор<span className="text-[#a9382d] dark:text-accent-text">.ai</span>
      </span>
    </Link>
  );
}
