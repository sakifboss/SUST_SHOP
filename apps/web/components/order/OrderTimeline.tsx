import { CheckCircle2 } from "lucide-react";
import { useFormatter, useTranslations } from "next-intl";

import type { OrderStatus } from "@/types/api";

export function OrderTimeline({ events }: { events: { status: OrderStatus; created_at: string }[] }) {
  const t = useTranslations("status");
  const format = useFormatter();
  return (
    <ol className="space-y-4">
      {events.map((e, i) => (
        <li key={`${e.status}-${e.created_at}`} className="relative flex gap-3">
          {i < events.length - 1 && <span className="absolute top-6 left-[9px] h-[calc(100%-4px)] w-px bg-border" aria-hidden />}
          <CheckCircle2 className={i === events.length - 1 ? "size-5 shrink-0 text-emerald-600" : "size-5 shrink-0 text-muted-foreground"} aria-hidden />
          <div>
            <p className="text-sm font-medium">{t(e.status)}</p>
            <p className="text-xs text-muted-foreground">
              <time dateTime={e.created_at}>{format.dateTime(new Date(e.created_at), { dateStyle: "medium", timeStyle: "short" })}</time>
            </p>
          </div>
        </li>
      ))}
    </ol>
  );
}
