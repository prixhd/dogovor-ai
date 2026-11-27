import { Shield } from "lucide-react";

export function AdminPageHead({ title, crumb, actions }: { title: string; crumb: string; actions?: React.ReactNode }) {
  return (
    <>
      <nav aria-label="Хлебные крошки" className="flex h-16 items-center gap-2 border-b border-line px-5 text-[15px] sm:px-8">
        <Shield className="size-4 text-text-2" />
        <span className="font-medium">Админка</span>
        <span className="text-text-2" aria-hidden>•</span>
        <span className="text-text-2">{crumb}</span>
      </nav>
      <div className="flex flex-wrap items-center gap-4 border-b border-line px-5 py-4 sm:px-8">
        <h1 className="font-display text-xl font-bold">{title}</h1>
        {actions && <div className="ml-auto flex flex-wrap items-center gap-2">{actions}</div>}
      </div>
    </>
  );
}
