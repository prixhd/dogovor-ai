"use client";

import { Eye, EyeOff } from "lucide-react";
import { useState, type ComponentProps } from "react";
import { cn } from "@/lib/cn";
import { FieldShell } from "./Field";

type Props = Omit<ComponentProps<"input">, "type"> & { label?: string; hint?: string; error?: string };

const control =
  "h-12 w-full rounded-xl border border-line-strong bg-surface pl-4 pr-12 text-ui text-text placeholder:text-text-2 transition-colors hover:border-text-2 focus:border-ai focus:outline-none focus:ring-4 focus:ring-ai/15 aria-invalid:border-danger aria-invalid:focus:ring-danger/15";

/** A password field with a show/hide button. The button is a toggle
 *  (aria-pressed) and keeps the focus in the field's group; the text is
 *  hidden again only by the user. */
export function PasswordInput({ label, hint, error, className, required, ...rest }: Props) {
  const [shown, setShown] = useState(false);
  return (
    <FieldShell label={label} hint={hint} error={error} className={className} required={required}>
      {(id, describedBy) => (
        <div className="relative">
          <input id={id} type={shown ? "text" : "password"} aria-describedby={describedBy} aria-invalid={!!error || undefined} required={required} autoCapitalize="off" spellCheck={false} className={control} {...rest} />
          <button
            type="button"
            onClick={() => setShown((s) => !s)}
            aria-pressed={shown}
            aria-controls={id}
            aria-label={shown ? "Скрыть пароль" : "Показать пароль"}
            className={cn("absolute inset-y-0 right-1 my-auto grid size-10 place-items-center rounded-full text-text-2 transition-colors hover:bg-surface-2 hover:text-text focus-visible:outline-none focus-visible:ring-4 focus-visible:ring-ai/15")}
          >
            {shown ? <EyeOff className="size-5" aria-hidden /> : <Eye className="size-5" aria-hidden />}
          </button>
        </div>
      )}
    </FieldShell>
  );
}
