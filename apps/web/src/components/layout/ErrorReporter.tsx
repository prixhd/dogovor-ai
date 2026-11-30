"use client";

import { useEffect } from "react";
import { reportError } from "@/lib/reportError";

/** Reports uncaught browser errors and rejected promises to the API. */
export function ErrorReporter() {
  useEffect(() => {
    const onError = (e: ErrorEvent) => reportError("browser", e.error ?? e.message, window.location.pathname);
    const onRejection = (e: PromiseRejectionEvent) => reportError("browser", e.reason, window.location.pathname);
    window.addEventListener("error", onError);
    window.addEventListener("unhandledrejection", onRejection);
    return () => {
      window.removeEventListener("error", onError);
      window.removeEventListener("unhandledrejection", onRejection);
    };
  }, []);
  return null;
}
