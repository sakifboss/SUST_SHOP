import { useTranslations } from "next-intl";

import { cn } from "@/lib/utils";
import type { OrderStatus } from "@/types/api";

const STYLES: Record<OrderStatus, string> = {
  PENDING_PAYMENT: "bg-amber-100 text-amber-900 border-amber-200",
  PAYMENT_SUBMITTED: "bg-sky-100 text-sky-900 border-sky-200",
  PAYMENT_VERIFIED: "bg-indigo-100 text-indigo-900 border-indigo-200",
  CONFIRMED: "bg-emerald-100 text-emerald-900 border-emerald-200",
  PROCESSING: "bg-violet-100 text-violet-900 border-violet-200",
  SHIPPED: "bg-blue-100 text-blue-900 border-blue-200",
  DELIVERED: "bg-green-600 text-white border-green-600",
  CANCELLED: "bg-zinc-200 text-zinc-800 border-zinc-300",
  PAYMENT_REJECTED: "bg-red-100 text-red-900 border-red-200",
};

export function OrderStatusBadge({ status, className }: { status: OrderStatus; className?: string }) {
  const t = useTranslations("status");
  return (
    <span className={cn("inline-flex items-center rounded-full border px-2.5 py-0.5 text-xs font-semibold whitespace-nowrap", STYLES[status], className)}>
      {t(status)}
    </span>
  );
}
