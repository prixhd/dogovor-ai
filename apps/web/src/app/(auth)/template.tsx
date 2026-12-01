import type { ReactNode } from "react";

/**
 * Re-mounted on every navigation (unlike the layout), so each page eases in
 * with a short fade instead of popping in; reduced motion turns it off.
 */
export default function Template({ children }: { children: ReactNode }) {
  return <div className="page-in">{children}</div>;
}
