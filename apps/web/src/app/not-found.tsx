import type { Metadata } from "next";
import { NotFoundView } from "@/components/layout/NotFoundView";

export const metadata: Metadata = { title: "Страница не найдена" } // Next adds noindex to 404 itself;

export default function NotFound() {
  return <NotFoundView main />;
}
