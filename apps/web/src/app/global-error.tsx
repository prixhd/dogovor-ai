"use client";

import { useEffect } from "react";
import { reportError } from "@/lib/reportError";

/** Last resort when the root layout itself fails: plain markup, no app styles. */
export default function GlobalError({ error, reset }: { error: Error & { digest?: string }; reset: () => void }) {
  useEffect(() => {
    reportError("browser", error, window.location.pathname);
  }, [error]);
  return (
    <html lang="ru">
      <body style={{ fontFamily: "system-ui, sans-serif", display: "grid", placeItems: "center", minHeight: "100dvh", margin: 0, textAlign: "center", padding: 16 }}>
        <div>
          <h1 style={{ fontSize: 28 }}>Что-то пошло не так</h1>
          <p>Мы уже знаем об ошибке. Обновите страницу или попробуйте позже.</p>
          <button onClick={reset} style={{ marginTop: 12, padding: "10px 20px", borderRadius: 999, border: "1px solid #ccc", cursor: "pointer" }}>Попробовать снова</button>
        </div>
      </body>
    </html>
  );
}
