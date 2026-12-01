import type { LucideIcon } from "lucide-react";
import Link from "next/link";

import { cn } from "@/lib/utils";

export function DashboardStatCard({
  label,
  value,
  icon: Icon,
  href,
  tone = "default",
  hint,
}: {
  label: string;
  value: React.ReactNode;
  icon: LucideIcon;
  href?: string;
  tone?: "default" | "warning" | "success";
  hint?: string;
}) {
  const body = (
    <div
      className={cn(
        "flex h-full items-start justify-between gap-3 rounded-xl border bg-card p-4 transition-shadow",
        href && "hover:shadow-md",
        tone === "warning" && "border-amber-300 bg-amber-50",
        tone === "success" && "border-emerald-200 bg-emerald-50",
      )}
    >
      <div className="space-y-1">
        <p className="text-sm text-muted-foreground">{label}</p>
        <p className="text-2xl font-bold tabular-nums">{value}</p>
        {hint && <p className="text-xs text-muted-foreground">{hint}</p>}
      </div>
      <Icon className="size-5 shrink-0 text-muted-foreground" aria-hidden />
    </div>
  );
  return href ? (
    <Link href={href} className="block h-full">
      {body}
    </Link>
  ) : (
    body
  );
}
