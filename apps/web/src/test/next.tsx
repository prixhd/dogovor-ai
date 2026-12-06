// Stand-ins for Next's router hooks and Link: components under test run
// outside the app router. Tests import `nav` to set the query or read pushes.
import type { AnchorHTMLAttributes, ReactNode } from "react";
import { vi } from "vitest";

export const nav = {
  params: new URLSearchParams(),
  path: "/",
  push: vi.fn(),
  replace: vi.fn(),
  reset(query = "", path = "/") {
    this.params = new URLSearchParams(query);
    this.path = path;
    this.push.mockReset();
    this.replace.mockReset();
  },
};

export const navigationMock = {
  useRouter: () => ({ push: nav.push, replace: nav.replace, back: vi.fn(), refresh: vi.fn(), prefetch: vi.fn() }),
  useSearchParams: () => nav.params,
  usePathname: () => nav.path,
};

export function LinkMock({ href, children, ...rest }: { href: string | { pathname?: string }; children?: ReactNode } & Omit<AnchorHTMLAttributes<HTMLAnchorElement>, "href">) {
  return (
    <a href={typeof href === "string" ? href : (href.pathname ?? "")} {...rest}>
      {children}
    </a>
  );
}
